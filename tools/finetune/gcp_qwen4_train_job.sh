#!/usr/bin/env bash
# Self-terminating GCP Spot 4xA100-40GB (a2-highgpu-4g) trainer for Qwen/Qwen4-35B-A3B.
# Streams live loss/GPU/cost telemetry + 50-step checkpoints to GCS, exports LoRA adapter,
# merged BF16 safetensors, and Q4_K_M GGUF, then deletes its own VM on EXIT under all paths.
set -euo pipefail

WORK_DIR="${WORK_DIR:-/var/lib/ailang-finetune}"
mkdir -p "$WORK_DIR/logs" "$WORK_DIR/tmp" "$WORK_DIR/hf_cache"
export HF_HOME="$WORK_DIR/hf_cache"
export TMPDIR="$WORK_DIR/tmp"
export HF_XET_HIGH_PERFORMANCE=1
export USE_HUB_KERNELS=OFF
export FLA_CACHE_MODE=full
export TOKENIZERS_PARALLELISM="false"

JOB_LOG="$WORK_DIR/logs/job.log"
exec > >(tee -a "$JOB_LOG") 2>&1

meta_get() {
  curl -fsSL -H "Metadata-Flavor: Google" "http://metadata.google.internal/computeMetadata/v1/$1" 2>/dev/null || true
}

VM_NAME="${VM_NAME:-$(meta_get instance/name)}"
VM_ZONE_RAW="$(meta_get instance/zone)"
VM_ZONE="${VM_ZONE:-${VM_ZONE_RAW##*/}}"
VM_MTYPE_RAW="$(meta_get instance/machine-type)"
VM_MACHINE_TYPE="${VM_MACHINE_TYPE:-${VM_MTYPE_RAW##*/}}"
VM_PROJECT="${VM_PROJECT:-$(meta_get project/project-id)}"
GCS_BUCKET="${GCS_BUCKET:-$(meta_get instance/attributes/gcs_bucket)}"
RUN_ID="${RUN_ID:-$(meta_get instance/attributes/run_id)}"
BUNDLE_GCS="${BUNDLE_GCS:-$(meta_get instance/attributes/bundle_gcs)}"
BASE_MODEL="${BASE_MODEL:-$(meta_get instance/attributes/base_model)}"
LORA_RANK="${LORA_RANK:-$(meta_get instance/attributes/lora_rank)}"
LORA_ALPHA="${LORA_ALPHA:-$(meta_get instance/attributes/lora_alpha)}"
NUM_EPOCHS="${NUM_EPOCHS:-$(meta_get instance/attributes/num_epochs)}"
SPOT_HOURLY_USD="${SPOT_HOURLY_USD:-$(meta_get instance/attributes/spot_hourly_usd)}"

MAX_SEQ_LEN="${MAX_SEQ_LEN:-$(meta_get instance/attributes/max_seq_len)}"
LEARNING_RATE="${LEARNING_RATE:-$(meta_get instance/attributes/learning_rate)}"
EXPERTS_IMPL="${EXPERTS_IMPL:-$(meta_get instance/attributes/experts_impl)}"
SKIP_ON_VM_GGUF="${SKIP_ON_VM_GGUF:-$(meta_get instance/attributes/skip_on_vm_gguf)}"
BASE_MODEL="${BASE_MODEL:-Qwen/Qwen4-35B-A3B}"
LORA_RANK="${LORA_RANK:-32}"
LORA_ALPHA="${LORA_ALPHA:-64}"
NUM_EPOCHS="${NUM_EPOCHS:-1.0}"
MAX_SEQ_LEN="${MAX_SEQ_LEN:-8192}"
LEARNING_RATE="${LEARNING_RATE:-5e-5}"
EXPERTS_IMPL="${EXPERTS_IMPL:-}"
SKIP_ON_VM_GGUF="${SKIP_ON_VM_GGUF:-1}"
RUN_ID="${RUN_ID:-qwen4-35b-a3b-v1}"
SPOT_HOURLY_USD="${SPOT_HOURLY_USD:-5.21}"
GCS_RUN_URI="gs://${GCS_BUCKET}/${RUN_ID}"

START_EPOCH="$(date +%s)"
START_UTC="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
OUT_DIR="$WORK_DIR/out"
MERGED_DIR="$WORK_DIR/merged_bf16"
mkdir -p "$OUT_DIR"

write_billing_meter() {
  local phase="$1" rc="${2:-0}"
  local now_ep now_utc elapsed
  now_ep="$(date +%s)"
  now_utc="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
  elapsed=$(( now_ep - START_EPOCH ))
  python3 - "$WORK_DIR/logs/billing_meter.json" "$VM_NAME" "$VM_ZONE" "$VM_PROJECT" "${VM_MACHINE_TYPE:-unknown}" "$START_UTC" "$now_utc" "$elapsed" "$SPOT_HOURLY_USD" "$phase" "$rc" <<'PYEOF'
import json, sys
path, vm, zone, proj, mtype, s_utc, e_utc, el_s, rate_s, phase, rc_s = sys.argv[1:12]
el = int(el_s)
hrs = el / 3600.0
rate = float(rate_s)
doc = {
    "vm_name": vm,
    "zone": zone,
    "project": proj,
    "machine_type": f"{mtype} (Spot + 600GB pd-ssd)",
    "start_utc": s_utc,
    "updated_utc": e_utc,
    "elapsed_seconds": el,
    "elapsed_hours": round(hrs, 4),
    "spot_hourly_rate_usd_est": rate,
    "accrued_spot_usd_est": round(hrs * rate, 2),
    "phase": phase,
    "exit_code": int(rc_s),
}
with open(path, "w", encoding="utf-8") as fh:
    json.dump(doc, fh, indent=2)
PYEOF
}

SYNC_PID=""
sync_once() {
  [ -n "$GCS_BUCKET" ] || return 0
  nvidia-smi --query-gpu=timestamp,index,name,utilization.gpu,memory.used,memory.total,power.draw --format=csv > "$WORK_DIR/logs/gpu_latest.csv" 2>/dev/null || true
  gcloud storage cp "$WORK_DIR/logs/"* "$GCS_RUN_URI/logs/" --quiet 2>/dev/null || true
  for f in mask_audit_report.json loss_log.jsonl train_summary.json; do
    if [ -f "$OUT_DIR/$f" ]; then
      gcloud storage cp "$OUT_DIR/$f" "$GCS_RUN_URI/metrics/$f" --quiet 2>/dev/null || true
    fi
  done
  if [ -f "$OUT_DIR/adapter/adapter_config.json" ] && [ ! -f "$WORK_DIR/.adapter_synced" ]; then
    gcloud storage rsync -r "$OUT_DIR/adapter" "$GCS_RUN_URI/adapter" --quiet 2>/dev/null && touch "$WORK_DIR/.adapter_synced" || true
  fi
  for ck in "$OUT_DIR"/checkpoint-*; do
    [ -d "$ck" ] || continue
    ck_base="$(basename "$ck")"
    if [ -f "$ck/trainer_state.json" ] && [ ! -f "$ck/.gcs_synced" ]; then
      gcloud storage rsync -r "$ck" "$GCS_RUN_URI/checkpoints/$ck_base" --quiet 2>/dev/null && touch "$ck/.gcs_synced" || true
    fi
  done
}

finalize_and_shutdown() {
  local rc=$?
  set +e
  echo "[finalize] job exiting with rc=$rc at $(date -u +"%Y-%m-%dT%H:%M:%SZ")"
  if [ -n "$SYNC_PID" ]; then
    kill "$SYNC_PID" 2>/dev/null || true
  fi
  local final_phase="COMPLETED"
  [ "$rc" -eq 0 ] || final_phase="FAILED_RC_${rc}"
  write_billing_meter "$final_phase" "$rc"
  sync_once
  echo "[finalize] deleting Spot VM $VM_NAME in $VM_ZONE (project=$VM_PROJECT) to stop all billing..."
  if [ -n "$VM_NAME" ] && [ -n "$VM_ZONE" ] && [ -n "$VM_PROJECT" ]; then
    gcloud compute instances delete "$VM_NAME" --zone="$VM_ZONE" --project="$VM_PROJECT" --quiet || shutdown -h now
  else
    shutdown -h now
  fi
}
trap finalize_and_shutdown EXIT

# Hard 4.75h userspace watchdog backing up GCE's --max-run-duration=5h
( sleep 17100 && echo "[watchdog] 4.75h hard cap hit; shutting down" && kill -TERM $$ 2>/dev/null && sleep 20 && shutdown -h now ) &

echo "=== AILANG Tier-2 Fine-Tune Job Starting ($START_UTC) ==="
echo "VM=$VM_NAME ZONE=$VM_ZONE PROJECT=$VM_PROJECT GCS=$GCS_RUN_URI BASE=$BASE_MODEL"
df -h "$WORK_DIR"

write_billing_meter "BOOT_AND_GPU_CHECK" 0
for _ in $(seq 1 30); do
  if nvidia-smi -L 2>/dev/null | grep -q "GPU 0:"; then
    break
  fi
  sleep 5
done
nvidia-smi

# Start 45-second live telemetry & checkpoint sync daemon
(
  while true; do
    sleep 45
    write_billing_meter "$(cat "$WORK_DIR/.phase" 2>/dev/null || echo RUNNING)" 0
    sync_once
  done
) &
SYNC_PID=$!

echo "ENV_SETUP" > "$WORK_DIR/.phase"
PY=""
for cand in /opt/conda/bin/python /opt/conda/envs/pytorch/bin/python /usr/bin/python3 python3; do
  if command -v "$cand" >/dev/null 2>&1 && "$cand" -c "import torch; assert torch.cuda.is_available(); print(torch.__version__, torch.cuda.device_count())" 2>/dev/null; then
    PY="$cand"
    break
  fi
done
if [ -z "$PY" ]; then
  echo "FATAL: no CUDA-enabled PyTorch python found on Deep Learning VM"
  exit 1
fi
echo "[env] selected base PY=$PY"
export DEBIAN_FRONTEND=noninteractive
apt-get -o DPkg::Lock::Timeout=180 update -qq && apt-get -o DPkg::Lock::Timeout=180 install -y -qq python3-dev python3.12-dev build-essential cmake >/dev/null
test -f /usr/include/python3.12/Python.h || { echo "FATAL: missing Python.h for Triton JIT"; exit 1; }
"$PY" -m venv --without-pip --system-site-packages "$WORK_DIR/venv"
PY="$WORK_DIR/venv/bin/python"
echo "[env] activated zero-apt system-site-packages venv PY=$PY (Python.h verified)"

"$PY" -m pip install --upgrade --quiet \
  tiktoken xgrammar pillow bitsandbytes flash-linear-attention huggingface_hub accelerate safetensors sentencepiece protobuf jinja2 pyyaml regex requests tqdm packaging gguf
"$PY" -m pip install --upgrade --quiet \
  "git+https://github.com/huggingface/transformers.git" \
  "git+https://github.com/huggingface/peft.git"
# Optional prebuilt fast conv1d wheel (binary-only so it never compiles from source)
"$PY" -m pip install --only-binary=:all: --quiet causal-conv1d 2>/dev/null || true

"$PY" -c "import torch, transformers, peft, tiktoken; print('torch=', torch.__version__, 'gpus=', torch.cuda.device_count(), 'transformers=', transformers.__version__, 'peft=', peft.__version__)"
GPU_COUNT="$("$PY" -c "import torch; print(torch.cuda.device_count())")"
if [ "${GPU_COUNT:-0}" -le 2 ]; then
  export PYTORCH_CUDA_ALLOC_CONF="expandable_segments:True"
  export PYTORCH_ALLOC_CONF="expandable_segments:True"
  echo "[env] enabled expandable_segments for ${GPU_COUNT}-GPU tight VRAM layout"
else
  unset PYTORCH_CUDA_ALLOC_CONF PYTORCH_ALLOC_CONF || true
  echo "[env] using standard CUDA caching allocator on ${GPU_COUNT} GPUs"
fi

echo "STAGE_DATASET" > "$WORK_DIR/.phase"
mkdir -p "$WORK_DIR/bundle" "$HF_HOME/hub"
gcloud storage cp "$BUNDLE_GCS" "$WORK_DIR/corpus.tar.gz"
tar -xzf "$WORK_DIR/corpus.tar.gz" -C "$WORK_DIR/bundle"
ls -la "$WORK_DIR/bundle" "$WORK_DIR/bundle/dataset"

if [ "${ALLOW_SKIP_PREFLIGHT:-0}" != "1" ]; then
  if [ ! -f "$WORK_DIR/bundle/preflight_gate.py" ]; then
    echo "FATAL: bundle missing preflight_gate.py (run tools/finetune/preflight_gate.py locally before bundling)"
    exit 1
  fi
  "$PY" "$WORK_DIR/bundle/preflight_gate.py" --dataset "$WORK_DIR/bundle/dataset" --verify-receipt-only
else
  echo "[preflight] WARN: ALLOW_SKIP_PREFLIGHT=1 set — bypassing preflight_receipt.json check"
fi

echo "STAGE_BASE_MODEL" > "$WORK_DIR/.phase"
write_billing_meter "STAGE_BASE_MODEL" 0
VM_REGION="${VM_ZONE%-*}"
BUCKET_LOC="$(gcloud storage buckets describe "gs://${GCS_BUCKET}" --format='value(location)' 2>/dev/null | tr '[:upper:]' '[:lower:]' || true)"
SAME_REGION_CACHE=0
if [ -n "$GCS_BUCKET" ] && [ -n "$BUCKET_LOC" ] && [ "$BUCKET_LOC" = "$VM_REGION" ]; then
  SAME_REGION_CACHE=1
else
  echo "[hf-cache] WARN: bucket gs://${GCS_BUCKET} (location=${BUCKET_LOC:-unknown}) != VM region (${VM_REGION}); skipping GCS hf_cache to avoid inter-region egress!"
fi
if [ "$SAME_REGION_CACHE" -eq 1 ] && gcloud storage ls "gs://${GCS_BUCKET}/hf_cache/.qwen4_ready" >/dev/null 2>&1; then
  echo "[hf-cache] pulling warm Qwen4 shards from same-region gs://${GCS_BUCKET}/hf_cache/hub ($BUCKET_LOC) ..."
  gcloud storage rsync -r "gs://${GCS_BUCKET}/hf_cache/hub" "$HF_HOME/hub" --quiet
else
  echo "[hf-cache] downloading $BASE_MODEL from HuggingFace (free internet ingress) ..."
  "$PY" -c "from huggingface_hub import snapshot_download; p = snapshot_download('$BASE_MODEL'); print('[hf-cache] downloaded to', p)"
  if [ "$SAME_REGION_CACHE" -eq 1 ]; then
    echo "[hf-cache] seeding same-region gs://${GCS_BUCKET}/hf_cache/hub ($BUCKET_LOC) ..."
    gcloud storage rsync -r "$HF_HOME/hub" "gs://${GCS_BUCKET}/hf_cache/hub" --quiet && \
      printf '%s\n' "$START_UTC" | gcloud storage cp - "gs://${GCS_BUCKET}/hf_cache/.qwen4_ready" --quiet || true
  fi
fi

# Restore any prior checkpoints if resuming after a Spot preemption
gcloud storage rsync -r "$GCS_RUN_URI/checkpoints" "$OUT_DIR" --quiet 2>/dev/null || true

echo "TRAINING_2_EPOCHS_BF16_LORA" > "$WORK_DIR/.phase"
write_billing_meter "TRAINING_2_EPOCHS_BF16_LORA" 0
sync_once

"$PY" "$WORK_DIR/bundle/qwen4_sft.py" \
  --mode train \
  --bf16-lora \
  --no-routed-expert-lora \
  ${EXPERTS_IMPL:+--experts-impl "$EXPERTS_IMPL"} \
  --resume-if-exists \
  --base-model "$BASE_MODEL" \
  --dataset "$WORK_DIR/bundle/dataset" \
  --output-dir "$OUT_DIR" \
  --num-train-epochs "$NUM_EPOCHS" \
  --save-steps 25 \
  --max-seq-length "$MAX_SEQ_LEN" \
  --lora-rank "$LORA_RANK" \
  --lora-alpha "$LORA_ALPHA" \
  --lora-dropout 0.0 \
  --learning-rate "$LEARNING_RATE" \
  --per-device-train-batch-size 1 \
  --gradient-accumulation-steps 8 \
  --export-merged-dir "$MERGED_DIR"

echo "SYNC_ADAPTER_AND_MERGED_BF16" > "$WORK_DIR/.phase"
write_billing_meter "SYNC_ADAPTER_AND_MERGED_BF16" 0
gcloud storage rsync -r "$OUT_DIR/adapter" "$GCS_RUN_URI/adapter"
gcloud storage cp "$OUT_DIR/train_summary.json" "$OUT_DIR/loss_log.jsonl" "$OUT_DIR/mask_audit_report.json" "$GCS_RUN_URI/metrics/"
gcloud storage rsync -r "$MERGED_DIR" "$GCS_RUN_URI/merged_bf16"

if [ "${SKIP_ON_VM_GGUF:-0}" = "1" ]; then
  echo "[gguf] SKIP_ON_VM_GGUF=1: skipping CPU GGUF export on GPU VM (use \$0.12 n2-standard-32 gcp_qwen4_gguf_job.sh)"
else
echo "EXPORT_GGUF_Q4_K_M" > "$WORK_DIR/.phase"
write_billing_meter "EXPORT_GGUF_Q4_K_M" 0
if (
  set -euo pipefail
  if ! command -v cmake >/dev/null 2>&1 || ! command -v g++ >/dev/null 2>&1; then
    apt-get -o DPkg::Lock::Timeout=180 update -qq && apt-get -o DPkg::Lock::Timeout=180 install -y -qq cmake build-essential >/dev/null
  fi
  git clone --depth 1 https://github.com/ggml-org/llama.cpp.git "$WORK_DIR/llama.cpp"
  cmake -S "$WORK_DIR/llama.cpp" -B "$WORK_DIR/llama.cpp/build" -DGGML_CUDA=OFF -DLLAMA_CURL=OFF >/dev/null
  cmake --build "$WORK_DIR/llama.cpp/build" --config Release --target llama-quantize -j "$(nproc)" >/dev/null
  "$PY" -m pip install --quiet -r "$WORK_DIR/llama.cpp/requirements/requirements-convert_hf_to_gguf.txt" 2>/dev/null || true
  BF16_GGUF="$WORK_DIR/${RUN_ID}-bf16.gguf"
  Q4_GGUF="$WORK_DIR/${RUN_ID}-Q4_K_M.gguf"
  "$PY" "$WORK_DIR/llama.cpp/convert_hf_to_gguf.py" "$MERGED_DIR" --outfile "$BF16_GGUF" --outtype bf16
  "$WORK_DIR/llama.cpp/build/bin/llama-quantize" "$BF16_GGUF" "$Q4_GGUF" Q4_K_M "$(nproc)"
  rm -f "$BF16_GGUF"
  ls -lh "$Q4_GGUF"
  gcloud storage cp "$Q4_GGUF" "$GCS_RUN_URI/gguf/${RUN_ID}-Q4_K_M.gguf"
); then
  echo "[gguf] Q4_K_M GGUF successfully exported and uploaded to $GCS_RUN_URI/gguf/"
else
  echo "[gguf] WARN: on-VM GGUF conversion skipped/failed; adapter + merged_bf16 are safely in $GCS_RUN_URI/"
fi
fi

echo "=== Training & Artifact Sync Complete ==="
