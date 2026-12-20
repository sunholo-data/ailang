#!/usr/bin/env bash
# Self-terminating CPU-only Seoul Spot VM builder: converts same-region merged_bf16/ -> Q4_K_M GGUF.
# Runs in asia-northeast3 ($0.00 VM<->GCS transfer), uploads Q4_K_M GGUF + sha256, and deletes itself on EXIT.
set -euo pipefail

WORK_DIR="/var/lib/ailang-gguf"
mkdir -p "$WORK_DIR/logs" "$WORK_DIR/merged_bf16"
JOB_LOG="$WORK_DIR/logs/gguf_job.log"
exec > >(tee -a "$JOB_LOG") 2>&1

meta_get() {
  curl -fsSL -H "Metadata-Flavor: Google" "http://metadata.google.internal/computeMetadata/v1/$1" 2>/dev/null || true
}

VM_NAME="$(meta_get instance/name)"
VM_ZONE_RAW="$(meta_get instance/zone)"
VM_ZONE="${VM_ZONE_RAW##*/}"
VM_PROJECT="$(meta_get project/project-id)"
GCS_BUCKET="$(meta_get instance/attributes/gcs_bucket)"
RUN_ID="$(meta_get instance/attributes/run_id)"
GCS_RUN_URI="gs://${GCS_BUCKET}/${RUN_ID}"

finalize() {
  local rc=$?
  set +e
  echo "[gguf-finalize] exiting with rc=$rc at $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  gcloud storage cp "$JOB_LOG" "$GCS_RUN_URI/logs/gguf_job.log" --quiet 2>/dev/null || true
  if [ -n "$VM_NAME" ] && [ -n "$VM_ZONE" ] && [ -n "$VM_PROJECT" ]; then
    gcloud compute instances delete "$VM_NAME" --zone="$VM_ZONE" --project="$VM_PROJECT" --quiet || shutdown -h now
  else
    shutdown -h now
  fi
}
trap finalize EXIT

# Hard 90-min watchdog
( sleep 5400 && echo "[watchdog] 90m cap hit" && kill -TERM $$ 2>/dev/null && sleep 15 && shutdown -h now ) &

echo "=== Qwen4-35B-A3B CPU-Only GGUF Builder Starting ($(date -u +%Y-%m-%dT%H:%M:%SZ)) ==="
echo "VM=$VM_NAME ZONE=$VM_ZONE PROJECT=$VM_PROJECT GCS=$GCS_RUN_URI CPUS=$(nproc)"
df -h "$WORK_DIR"
free -h

# Ensure same-region GCS bucket to guarantee $0 inter-region egress
VM_REGION="${VM_ZONE%-*}"
BUCKET_LOC="$(gcloud storage buckets describe "gs://${GCS_BUCKET}" --format='value(location)' 2>/dev/null | tr '[:upper:]' '[:lower:]' || true)"
if [ "$BUCKET_LOC" != "$VM_REGION" ]; then
  echo "FATAL: bucket location ($BUCKET_LOC) != VM region ($VM_REGION) — refusing cross-region 104GB pull!"
  exit 2
fi
echo "[region-check PASS] VM=$VM_REGION bucket=$BUCKET_LOC ($0 egress)"

export DEBIAN_FRONTEND=noninteractive
apt-get -o DPkg::Lock::Timeout=180 update -qq
apt-get -o DPkg::Lock::Timeout=180 install -y -qq git cmake build-essential python3-venv python3-pip >/dev/null

python3 -m venv "$WORK_DIR/venv"
PY="$WORK_DIR/venv/bin/python"
"$PY" -m pip install --upgrade --quiet pip
"$PY" -m pip install --quiet --index-url https://download.pytorch.org/whl/cpu torch
"$PY" -m pip install --quiet safetensors sentencepiece protobuf jinja2 pyyaml regex requests tqdm packaging gguf tiktoken xgrammar pillow mistral-common
"$PY" -m pip install --quiet "git+https://github.com/huggingface/transformers.git"

# Pull merged_bf16 from same-region Seoul GCS ($0 egress) AND build llama.cpp in parallel
echo "[stage] pulling merged_bf16/ from $GCS_RUN_URI/merged_bf16 + building llama-quantize..."
gcloud storage rsync -r "$GCS_RUN_URI/merged_bf16" "$WORK_DIR/merged_bf16" --quiet &
PID_SYNC=$!

git clone --depth 1 https://github.com/ggml-org/llama.cpp.git "$WORK_DIR/llama.cpp"
cmake -S "$WORK_DIR/llama.cpp" -B "$WORK_DIR/llama.cpp/build" -DGGML_CUDA=OFF -DLLAMA_CURL=OFF >/dev/null
cmake --build "$WORK_DIR/llama.cpp/build" --config Release --target llama-quantize -j "$(nproc)" >/dev/null

wait "$PID_SYNC"
ls -lh "$WORK_DIR/merged_bf16" | head -n 30

# Patch llama.cpp's AutoTokenizer.from_pretrained calls to pass trust_remote_code=True for Qwen4 custom tokenizer
"$PY" - "$WORK_DIR/llama.cpp" <<'PYEOF'
import pathlib, re, sys
root = pathlib.Path(sys.argv[1])
patched = 0
for p in list(root.glob("*.py")) + list((root / "conversion").glob("*.py")):
    txt = p.read_text(encoding="utf-8", errors="ignore")
    if "AutoTokenizer.from_pretrained(" in txt and "trust_remote_code" not in txt:
        new_txt = re.sub(
            r"AutoTokenizer\.from_pretrained\(([^)]*)\)",
            lambda m: f"AutoTokenizer.from_pretrained({m.group(1)}, trust_remote_code=True)" if "trust_remote_code" not in m.group(1) else m.group(0),
            txt,
        )
        if new_txt != txt:
            p.write_text(new_txt, encoding="utf-8")
            patched += 1
            print(f"[patch] added trust_remote_code=True in {p}")
print(f"[patch] total files patched: {patched}")
PYEOF

# Upload early log snapshot
gcloud storage cp "$JOB_LOG" "$GCS_RUN_URI/logs/gguf_job.log" --quiet 2>/dev/null || true

BF16_GGUF="$WORK_DIR/ailang-qwen4-35b-a3b-v1-bf16.gguf"
Q4_GGUF="$WORK_DIR/ailang-qwen4-35b-a3b-v1-Q4_K_M.gguf"

echo "[convert] running convert_hf_to_gguf.py -> BF16 GGUF..."
"$PY" "$WORK_DIR/llama.cpp/convert_hf_to_gguf.py" "$WORK_DIR/merged_bf16" --outfile "$BF16_GGUF" --outtype bf16
ls -lh "$BF16_GGUF"
gcloud storage cp "$JOB_LOG" "$GCS_RUN_URI/logs/gguf_job.log" --quiet 2>/dev/null || true

echo "[quantize] quantizing BF16 -> Q4_K_M using $(nproc) threads..."
"$WORK_DIR/llama.cpp/build/bin/llama-quantize" "$BF16_GGUF" "$Q4_GGUF" Q4_K_M "$(nproc)"
rm -f "$BF16_GGUF"
ls -lh "$Q4_GGUF"
sha256sum "$Q4_GGUF" > "$WORK_DIR/ailang-qwen4-35b-a3b-v1-Q4_K_M.gguf.sha256"
cat "$WORK_DIR/ailang-qwen4-35b-a3b-v1-Q4_K_M.gguf.sha256"

echo "[upload] uploading Q4_K_M GGUF + sha256 to $GCS_RUN_URI/gguf/ ($0 same-region Seoul)..."
gcloud storage cp "$Q4_GGUF" "$WORK_DIR/ailang-qwen4-35b-a3b-v1-Q4_K_M.gguf.sha256" "$GCS_RUN_URI/gguf/"
echo "=== GGUF Export Complete ($(date -u +%Y-%m-%dT%H:%M:%SZ)) ==="
