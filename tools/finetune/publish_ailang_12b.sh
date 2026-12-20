#!/bin/bash
# End-to-end Ollama Hub + Hugging Face versioned publisher for AILANG 12B (default: v1.1.0, preserving v1.0.0 tags):
#   1. Tags & pushes versioned + latest mxfp8 and nvfp4 4-bit models to Ollama Hub (marked/ailang-gemma-4-12b:{v1.1.0,latest,v1.1.0-nvfp4,nvfp4})
#   2. Fuses mixed 8-bit/4-bit MLX checkpoint (+ multimodal towers + lora/), writes Apache-2.0 Model Card, uploads & tags v1.1.0 on Sunholo/ailang-gemma-4-12b-mlx-4bit
#   3. Reuses (or fuses) dequantized BF16 safetensors (+ multimodal towers + lora/ + Modelfile + ft-compact-v1.md + LICENSE), uploads & tags v1.1.0 on Sunholo/ailang-gemma-4-12b
#   4. Cleans temporary staging / BF16 folders so disk free space stays ~60 GiB
set -u

VERSION=${VERSION:-v1.1.0}
REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7D=${P7D:-$FT/pilot7d}
PY=${PY:-$FT/.venv/bin/python}
BASE=${BASE:-$HOME/models/gemma-4-12B-it-4bit}
ADAPTER_DIR=${ADAPTER_DIR:-$FT/pilot5/g2d/adapters}
FUSED_EXISTING=${FUSED_EXISTING:-$FT/pilot5/g2d/fused}
MODFILE_EXISTING=${MODFILE_EXISTING:-$FT/pilot5/g2d/Modelfile}
AILANG_BIN=${AILANG_BIN:-$HOME/go/bin/ailang}
PUB_STAGE=${PUB_STAGE:-$P7D/publish_stage}

OLLAMA_REPO=${OLLAMA_REPO:-marked/ailang-gemma-4-12b}
LOCAL_MXFP8=${LOCAL_MXFP8:-gemma4-12b-ailang-p5g2d}
LOCAL_NVFP4=${LOCAL_NVFP4:-gemma4-12b-ailang-p5g2d-nvfp4}

HF_REPO_BF16="Sunholo/ailang-gemma-4-12b"
HF_REPO_MLX4="Sunholo/ailang-gemma-4-12b-mlx-4bit"

mkdir -p "$P7D/state" "$PUB_STAGE"
LOG=$P7D/publish_${VERSION}.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
cd "$REPO" || exit 1

[ -f "$P7D/state/publish_${VERSION}.done" ] && { log "skip publish_${VERSION} (done)"; exit 0; }
[ -f "$ADAPTER_DIR/adapters.safetensors" ] || die "missing $ADAPTER_DIR/adapters.safetensors"

DIAG7_DIR="$REPO/eval_results/finetune-pilot5/agent/gemma4-12b-ailang-p5g2c-diag7-compact"
PAR16K_JSON="$REPO/eval_results/finetune-pilot5/parallel_16k_summary.json"

write_common_assets(){
  local dir=$1
  local variant=$2
  "$AILANG_BIN" prompt --version ft-compact-v1 > "$dir/ft-compact-v1.md" || die "prompt export failed"
  cat > "$dir/LICENSE" <<'EOF'
AILANG 12B is a model fine-tuned on AILANG code, based on Gemma 4 12B.
Gemma is a trademark of Google LLC.

                                 Apache License
                           Version 2.0, January 2004
                        http://www.apache.org/licenses/

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
EOF
  python3 -I tools/finetune/build_model_card.py \
    --variant "$variant" \
    --release "$VERSION" \
    --diag7-dir "$DIAG7_DIR" \
    --par16k-json "$PAR16K_JSON" \
    --pin-out "$dir/ailang_12b_version_pin.json" \
    --out "$dir/README.md" >> "$LOG" 2>&1 || die "build_model_card ($variant) failed"
}

upload_and_tag(){
  local dir=$1
  local repo_id=$2
  HF_HUB_DISABLE_XET=1 "$PY" - "$dir" "$repo_id" "$VERSION" <<'PYEOF' >> "$LOG" 2>&1 || die "HF upload to $repo_id failed"
import sys
import huggingface_hub as hh

folder, repo_id, ver = sys.argv[1:4]
api = hh.HfApi()
api.create_repo(repo_id=repo_id, repo_type="model", exist_ok=True, private=False)
print(f"Uploading {folder} -> {repo_id} ({ver}) ...", flush=True)
commit_info = api.upload_folder(
    folder_path=folder,
    repo_id=repo_id,
    repo_type="model",
    commit_message=f"Release AILANG 12B {ver} (Round 8 g2d Motoko/pi + nvfp4, Apache-2.0)",
)
try:
    api.delete_tag(repo_id=repo_id, repo_type="model", tag=ver)
except Exception:
    pass
api.create_tag(
    repo_id=repo_id,
    repo_type="model",
    tag=ver,
    revision="main",
    tag_message=f"AILANG 12B {ver} — 75.0% Held-Out Core in Motoko ollama_12b (v1.0.0 tag preserved)",
)
main_sha = api.repo_info(repo_id=repo_id, repo_type="model", revision="main").sha
tag_sha = api.repo_info(repo_id=repo_id, repo_type="model", revision=ver).sha
v100_sha = api.repo_info(repo_id=repo_id, repo_type="model", revision="v1.0.0").sha
print(f"SUCCESS: https://huggingface.co/{repo_id} main={main_sha[:8]} {ver}={tag_sha[:8]} v1.0.0={v100_sha[:8]}", flush=True)
assert main_sha == tag_sha and main_sha != v100_sha
PYEOF
}

if [ ! -f "$P7D/state/publish_ollama_${VERSION}.done" ]; then
  log "Tagging and pushing Ollama Hub releases ($OLLAMA_REPO:{$VERSION,latest,${VERSION}-nvfp4,nvfp4})..."
  ollama cp "$LOCAL_MXFP8" "${OLLAMA_REPO}:${VERSION}" >> "$LOG" 2>&1 || die "ollama cp ${VERSION} failed"
  ollama cp "$LOCAL_MXFP8" "${OLLAMA_REPO}:latest" >> "$LOG" 2>&1 || die "ollama cp latest failed"
  ollama cp "$LOCAL_NVFP4" "${OLLAMA_REPO}:${VERSION}-nvfp4" >> "$LOG" 2>&1 || die "ollama cp ${VERSION}-nvfp4 failed"
  ollama cp "$LOCAL_NVFP4" "${OLLAMA_REPO}:nvfp4" >> "$LOG" 2>&1 || die "ollama cp nvfp4 failed"
  for otag in "${VERSION}" "latest" "${VERSION}-nvfp4" "nvfp4"; do
    log "Pushing ${OLLAMA_REPO}:${otag}..."
    ollama push "${OLLAMA_REPO}:${otag}" >> "$LOG" 2>&1 || die "ollama push ${OLLAMA_REPO}:${otag} failed"
  done
  date -u +%FT%TZ > "$P7D/state/publish_ollama_${VERSION}.done"
  log "Ollama Hub push DONE (${VERSION}, latest, ${VERSION}-nvfp4, nvfp4; v1.0.0 preserved)"
fi

log "Acquiring rig lock for MLX fuse + Hugging Face uploads..."
/bin/bash -c '
  set -euo pipefail
  REPO="$1"; PY="$2"; BASE="$3"; ADAPTER_DIR="$4"; PUB_STAGE="$5"; FUSED_EXISTING="$6"; MODFILE_EXISTING="$7"
  HF_REPO_MLX4="$8"; HF_REPO_BF16="$9"; VERSION="${10}"; LOG="${11}"
  cd "$REPO"
  source tools/launchd/rig-lock.sh
  rig_lock_request_yield "finetune-publish-hf" 1800 || true
  rig_lock_acquire wait "finetune-publish-hf" || exit 1
  rig_lock_clear_yield "finetune-publish-hf"
  trap "rig_lock_release_owned" EXIT

  # 1. Mixed 8-bit/4-bit MLX export (~11.4 GiB; loop-free per Field Notes 34 & 36)
  if [ ! -f "$(dirname "$LOG")/state/publish_hf_mlx4_${VERSION}.done" ]; then
    rm -rf "$PUB_STAGE/mlx-4bit"
    echo "[$(date -u +%FT%TZ)] Fusing mixed 8-bit/4-bit MLX checkpoint..." | tee -a "$LOG"
    "$PY" -I - "$BASE" "$ADAPTER_DIR" "$PUB_STAGE/mlx-4bit" <<'\''PYFUSE'\'' >> "$LOG" 2>&1
import sys
from pathlib import Path
import mlx.nn as nn, mlx_lm
from mlx.utils import tree_unflatten
from mlx_lm.utils import save

base, adapter, out_dir = sys.argv[1:4]
model, tok, config = mlx_lm.load(base, adapter_path=adapter, return_config=True)
fused_8bit = []
q_overrides = dict(config.get("quantization", {"group_size": 64, "bits": 4, "mode": "affine"}))
for n, m in model.named_modules():
    if hasattr(m, "fuse"):
        fl = m.fuse(dequantize=True)
        fused_8bit.append((n, nn.QuantizedLinear.from_linear(fl, 64, 8, mode="affine")))
        q_overrides[n] = {"group_size": 64, "bits": 8, "mode": "affine"}
model.update_modules(tree_unflatten(fused_8bit))
config["quantization"] = q_overrides
save(Path(out_dir), base, model, tok, config, donate_model=False)
PYFUSE
    "$PY" -I tools/finetune/preserve_multimodal.py --base "$BASE" --fused "$PUB_STAGE/mlx-4bit" >> "$LOG" 2>&1
    mkdir -p "$PUB_STAGE/mlx-4bit/lora"
    cp "$ADAPTER_DIR/adapters.safetensors" "$ADAPTER_DIR/adapter_config.json" "$PUB_STAGE/mlx-4bit/lora/"
    echo "READY_MLX4"
  fi
' _ "$REPO" "$PY" "$BASE" "$ADAPTER_DIR" "$PUB_STAGE" "$FUSED_EXISTING" "$MODFILE_EXISTING" "$HF_REPO_MLX4" "$HF_REPO_BF16" "$VERSION" "$LOG" || die "mlx4 fuse failed"

if [ ! -f "$P7D/state/publish_hf_mlx4_${VERSION}.done" ]; then
  write_common_assets "$PUB_STAGE/mlx-4bit" "mlx-4bit"
  log "Uploading mixed 8-bit/4-bit MLX + lora/ checkpoint to $HF_REPO_MLX4 ($VERSION)..."
  upload_and_tag "$PUB_STAGE/mlx-4bit" "$HF_REPO_MLX4"
  rm -rf "$PUB_STAGE/mlx-4bit"
  date -u +%FT%TZ > "$P7D/state/publish_hf_mlx4_${VERSION}.done"
fi

if [ ! -f "$P7D/state/publish_hf_bf16_${VERSION}.done" ]; then
  BF16_DIR="$PUB_STAGE/fused-bf16"
  if [ -d "$FUSED_EXISTING" ] && [ -f "$FUSED_EXISTING/model-multimodal.safetensors" ]; then
    log "Reusing existing fused BF16 checkpoint at $FUSED_EXISTING..."
    BF16_DIR="$FUSED_EXISTING"
  else
    rm -rf "$BF16_DIR"
    log "Fusing dequantized BF16 multimodal checkpoint..."
    /bin/bash -c '
      set -euo pipefail
      cd "$1"
      source tools/launchd/rig-lock.sh
      rig_lock_request_yield "finetune-publish-bf16" 1800 || true
      rig_lock_acquire wait "finetune-publish-bf16" || exit 1
      rig_lock_clear_yield "finetune-publish-bf16"
      trap "rig_lock_release_owned" EXIT
      "$2" -I -m mlx_lm.fuse --model "$3" --adapter-path "$4" --save-path "$5" --dequantize
      "$2" -I tools/finetune/preserve_multimodal.py --base "$3" --fused "$5"
    ' _ "$REPO" "$PY" "$BASE" "$ADAPTER_DIR" "$BF16_DIR" >> "$LOG" 2>&1 || die "bf16 fuse failed"
  fi
  mkdir -p "$BF16_DIR/lora"
  cp "$ADAPTER_DIR/adapters.safetensors" "$ADAPTER_DIR/adapter_config.json" "$BF16_DIR/lora/" || die "copy lora failed"
  if [ -f "$MODFILE_EXISTING" ]; then
    sed "s|^FROM .*|FROM .|" "$MODFILE_EXISTING" > "$BF16_DIR/Modelfile"
  fi
  write_common_assets "$BF16_DIR" "bf16"
  log "Uploading BF16 + LoRA checkpoint to $HF_REPO_BF16 ($VERSION)..."
  upload_and_tag "$BF16_DIR" "$HF_REPO_BF16"
  rm -rf "$BF16_DIR"
  date -u +%FT%TZ > "$P7D/state/publish_hf_bf16_${VERSION}.done"
fi

date -u +%FT%TZ > "$P7D/state/publish_${VERSION}.done"
log "STAGE publish_${VERSION} DONE"
