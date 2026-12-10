#!/bin/bash
# End-to-end Hugging Face publisher for AILANG 12B (v1.0.0):
#   1. Fuses 4-bit MLX checkpoint (+ multimodal towers), writes Apache-2.0 Model Card, uploads & tags v1.0.0 on Sunholo/ailang-gemma-4-12b-mlx-4bit
#   2. Fuses dequantized BF16 safetensors (+ multimodal towers + lora/ adapter + Modelfile + ft-compact-v1.md + LICENSE), uploads & tags v1.0.0 on Sunholo/ailang-gemma-4-12b
#   3. Cleans temporary staging folders so disk free space stays ~60 GiB
set -u

REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7C=${P7C:-$FT/pilot7c}
PY=${PY:-$FT/.venv/bin/python}
BASE=${BASE:-$HOME/models/gemma-4-12B-it-4bit}
ADAPTER_DIR=${ADAPTER_DIR:-$FT/pilot5/g2c/adapters}
DIAG_BIN=${DIAG_BIN:-$FT/bin/ailang-diag7/ailang}
PUB_STAGE=${PUB_STAGE:-$P7C/publish_stage}

HF_REPO_BF16="Sunholo/ailang-gemma-4-12b"
HF_REPO_MLX4="Sunholo/ailang-gemma-4-12b-mlx-4bit"

mkdir -p "$P7C/state" "$PUB_STAGE"
LOG=$P7C/publish_hf.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
cd "$REPO" || exit 1

[ -f "$P7C/state/publish_hf.done" ] && { log "skip publish_hf (done)"; exit 0; }
[ -f "$ADAPTER_DIR/adapters.safetensors" ] || die "missing $ADAPTER_DIR/adapters.safetensors"

DIAG7_DIR="$REPO/eval_results/finetune-pilot5/agent/gemma4-12b-ailang-p5g2c-diag7-compact"
PAR16K_JSON="$REPO/eval_results/finetune-pilot5/parallel_16k_summary.json"

write_common_assets(){
  local dir=$1
  local variant=$2
  "$DIAG_BIN" prompt --version ft-compact-v1 > "$dir/ft-compact-v1.md" || die "prompt export failed"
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
    --diag7-dir "$DIAG7_DIR" \
    --par16k-json "$PAR16K_JSON" \
    --out "$dir/README.md" >> "$LOG" 2>&1 || die "build_model_card ($variant) failed"
}

upload_and_tag(){
  local dir=$1
  local repo_id=$2
  "$PY" - "$dir" "$repo_id" <<'PYEOF' >> "$LOG" 2>&1 || die "HF upload to $repo_id failed"
import sys
import huggingface_hub as hh

folder, repo_id = sys.argv[1:3]
api = hh.HfApi()
api.create_repo(repo_id=repo_id, repo_type="model", exist_ok=True, private=False)
print(f"Uploading {folder} -> {repo_id} ...", flush=True)
api.upload_folder(
    folder_path=folder,
    repo_id=repo_id,
    repo_type="model",
    commit_message="Release AILANG 12B v1.0.0 (Round 7.2 g2c, Apache-2.0)",
)
try:
    api.create_tag(
        repo_id=repo_id,
        repo_type="model",
        tag="v1.0.0",
        tag_message="AILANG 12B v1.0.0 — aligned with AILANG v1.0.0 language release",
    )
except Exception as e:
    print(f"Tag note ({repo_id}): {e}", flush=True)
print(f"SUCCESS: https://huggingface.co/{repo_id}", flush=True)
PYEOF
}

log "STAGE publish_hf START (waiting for agent_g2c_diag7 + parallel_16k.done before acquiring rig lock)"
while [ ! -f "$P7C/state/agent_g2c_diag7.done" ] || [ ! -f "$P7C/state/parallel_16k.done" ]; do
  sleep 10
done
log "evals complete; acquiring rig lock for Metal fuse + HF upload"
(
  source tools/launchd/rig-lock.sh
  rig_lock_acquire wait finetune-publish-hf || exit 1
  log "rig lock acquired by publish_hf ($$)"
  ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
  hb=$!
  trap 'kill $hb 2>/dev/null || true; rm -rf "$PUB_STAGE/mlx-4bit" "$PUB_STAGE/fused-bf16" 2>/dev/null || true; rig_lock_release_owned' EXIT

  # 1. Mixed 8-bit/4-bit MLX export + upload (~11.4 GB; never re-quantize LoRA to 4-bit per Field Note 34!)
  rm -rf "$PUB_STAGE/mlx-4bit"
  log "Fusing mixed 8-bit/4-bit MLX checkpoint..."
  "$PY" -I - "$BASE" "$ADAPTER_DIR" "$PUB_STAGE/mlx-4bit" <<'PYFUSE' >> "$LOG" 2>&1 || exit 2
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
  "$PY" -I tools/finetune/preserve_multimodal.py --base "$BASE" --fused "$PUB_STAGE/mlx-4bit" >> "$LOG" 2>&1 || exit 3
  mkdir -p "$PUB_STAGE/mlx-4bit/lora"
  cp "$ADAPTER_DIR/adapters.safetensors" "$ADAPTER_DIR/adapter_config.json" "$PUB_STAGE/mlx-4bit/lora/" || exit 3
  write_common_assets "$PUB_STAGE/mlx-4bit" "mlx-4bit"
  log "Uploading 4-bit MLX checkpoint to $HF_REPO_MLX4..."
  upload_and_tag "$PUB_STAGE/mlx-4bit" "$HF_REPO_MLX4"
  rm -rf "$PUB_STAGE/mlx-4bit"

  # 2. Full BF16 safetensors + LoRA adapter + Modelfile export & upload (~25 GB)
  rm -rf "$PUB_STAGE/fused-bf16"
  log "Fusing dequantized BF16 multimodal checkpoint..."
  "$PY" -I -m mlx_lm.fuse --model "$BASE" --adapter-path "$ADAPTER_DIR" --save-path "$PUB_STAGE/fused-bf16" --dequantize >> "$LOG" 2>&1 || exit 4
  "$PY" -I tools/finetune/preserve_multimodal.py --base "$BASE" --fused "$PUB_STAGE/fused-bf16" >> "$LOG" 2>&1 || exit 5
  mkdir -p "$PUB_STAGE/fused-bf16/lora"
  cp "$ADAPTER_DIR/adapters.safetensors" "$ADAPTER_DIR/adapter_config.json" "$PUB_STAGE/fused-bf16/lora/" || exit 6
  [ -f /tmp/Modelfile.ailang-12b ] && cp /tmp/Modelfile.ailang-12b "$PUB_STAGE/fused-bf16/Modelfile"
  write_common_assets "$PUB_STAGE/fused-bf16" "bf16"
  log "Uploading BF16 + LoRA checkpoint to $HF_REPO_BF16..."
  upload_and_tag "$PUB_STAGE/fused-bf16" "$HF_REPO_BF16"
  rm -rf "$PUB_STAGE/fused-bf16"
  exit 0
) || die "publish_hf failed"

date -u +%FT%TZ > "$P7C/state/publish_hf.done"
log "STAGE publish_hf DONE"
