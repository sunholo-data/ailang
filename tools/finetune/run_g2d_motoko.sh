#!/bin/bash
# Round 8 (g2d-motoko) + Calibrated 4-Bit Speed Co-Optimization Runner:
#   train_g2d -> serve_and_quantize_g2d -> eval_motoko_core -> eval_pi_core -> eval_standard_core
#
# Resumable via $P7D/state/<stage>.done.
# Note: never hold rig.lock across pilot5_run.sh or ailang eval-suite calls
# (both acquire rig.lock natively).
set -u

REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7D=${P7D:-$FT/pilot7d}
PY=${PY:-$FT/.venv/bin/python}
BASE=${BASE:-$HOME/models/gemma-4-12B-it-4bit}
EVALROOT=${EVALROOT:-$FT/evalroot}
MOTOKO_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}"
MOTOKO_SHIM_DIR="${MOTOKO_SHIM_DIR:-$P7D/motoko-bin}"
export MOTOKO_REPO MOTOKO_SHIM_DIR

RUN_ID=${RUN_ID:-g2d}
SRC_ADAPTER=${SRC_ADAPTER:-$FT/pilot5/g2b/adapters/adapters.safetensors}
MIX_G2D=${MIX_G2D:-$FT/mix-pilot7-$RUN_ID}
P5_DIR=$FT/pilot5/$RUN_ID
NAME_MXFP8=${NAME_MXFP8:-gemma4-12b-ailang-p5$RUN_ID}
NAME_NVFP4=${NAME_NVFP4:-gemma4-12b-ailang-p5${RUN_ID}-nvfp4}
DWQ_OUT=${DWQ_OUT:-$P7D/${RUN_ID}-mlx-dwq-4bit}

LR=${LR:-5.0e-6}
FT_GRAD_CLIP=${FT_GRAD_CLIP:-0.5}
SAVE_EVERY=${SAVE_EVERY:-250}
RANK=${RANK:-32}

mkdir -p "$P7D/state" "$P5_DIR/state"
LOG=$P7D/run.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
mark(){ date -u +%FT%TZ > "$P7D/state/$1.done"; log "STAGE $1 DONE"; }
cd "$REPO" || exit 1

with_gpu_lock(){
  /bin/bash -c '
    REPO="$1"; LOCK_NAME="$2"; shift 2
    cd "$REPO" || exit 1
    source tools/launchd/rig-lock.sh
    rig_lock_request_yield "$LOCK_NAME" 1800 || true
    rig_lock_acquire wait "$LOCK_NAME" || exit 1
    rig_lock_clear_yield "$LOCK_NAME"
    trap "rig_lock_release_owned" EXIT
    "$@"
  ' _ "$REPO" "$@"
}

stage_train_g2d(){
  [ -f "$SRC_ADAPTER" ] || die "missing g2b adapter: $SRC_ADAPTER"
  [ -f "$MIX_G2D/train.jsonl" ] || die "missing mix: $MIX_G2D/train.jsonl"
  local nt
  nt=$(wc -l < "$MIX_G2D/train.jsonl" | tr -d ' ')
  log "starting train_g2d from g2b ($nt iterations @ lr=$LR, clip=$FT_GRAD_CLIP)"
  env RUN="$RUN_ID" MIX="$MIX_G2D" EPOCHS=1.0 LR="$LR" FT_GRAD_CLIP="$FT_GRAD_CLIP" \
    SAVE_EVERY="$SAVE_EVERY" RANK="$RANK" \
    RESUME_FROM="$SRC_ADAPTER" RESUME_ITERS="$nt" RESUME_SEED=29 \
    /bin/bash tools/finetune/pilot5_run.sh train >> "$LOG" 2>&1 || die "train_g2d failed"
}

stage_serve_and_quantize_g2d(){
  [ -f "$P5_DIR/adapters/adapters.safetensors" ] || die "missing g2d adapter"
  with_gpu_lock "finetune-g2d-quant" /bin/bash -c '
    set -euo pipefail
    PY="$1"; BASE="$2"; P5_DIR="$3"; MIX_G2D="$4"; DWQ_OUT="$5"; NAME_MXFP8="$6"; NAME_NVFP4="$7"; P7D="$8"
    FUSED="$P5_DIR/fused"
    if [ -f "$FUSED/model-multimodal.safetensors" ] && [ -f "$FUSED/chat_template.jinja" ]; then
      echo "[quant] reusing existing fused BF16 checkpoint at $FUSED"
    else
      rm -rf "$FUSED"
      echo "[quant] fusing g2d to BF16..."
      "$PY" -I -m mlx_lm.fuse --model "$BASE" --adapter-path "$P5_DIR/adapters" --save-path "$FUSED" --dequantize
      "$PY" -I tools/finetune/preserve_multimodal.py --base "$BASE" --fused "$FUSED"
    fi

    COMPACT=$(cat "$HOME/models/finetune/evalroot/prompts/ft-compact-v1.md")
    python3 - "$FUSED" "$P5_DIR/Modelfile" "$COMPACT" <<'\''PYEOF'\''
import sys
fused, out_mf, sys_p = sys.argv[1:4]
mf = (
    f"FROM {fused}\n"
    f"PARAMETER temperature 1.0\n"
    f"PARAMETER top_p 0.95\n"
    f"PARAMETER top_k 64\n"
    f"PARAMETER num_ctx 16384\n"
    f"SYSTEM \"\"\"{sys_p}\"\"\"\n"
)
open(out_mf, "w", encoding="utf-8").write(mf)
PYEOF

    if ollama show "$NAME_MXFP8" >/dev/null 2>&1; then
      echo "[quant] reusing existing Ollama mxfp8 tag: $NAME_MXFP8"
    else
      echo "[quant] creating Ollama mxfp8 tag: $NAME_MXFP8"
      ollama create "$NAME_MXFP8" -q mxfp8 -f "$P5_DIR/Modelfile"
    fi

    echo "[quant] testing Ollama 4-bit nvfp4 tag: $NAME_NVFP4"
    if [ -s "$P7D/ollama_quant_bench.json" ] && ollama show "$NAME_NVFP4" >/dev/null 2>&1; then
      echo "[quant] reusing existing $P7D/ollama_quant_bench.json"
    elif ollama show "$NAME_NVFP4" >/dev/null 2>&1 || ollama create "$NAME_NVFP4" -q nvfp4 -f "$P5_DIR/Modelfile" > "$P7D/nvfp4_create.log" 2>&1; then
      echo "[quant] ollama nvfp4 ready; benchmarking mxfp8 vs nvfp4 decode tok/s and BST loop safety..."
      python3 - "$NAME_MXFP8" "$NAME_NVFP4" "$P7D/ollama_quant_bench.json" <<'\''PYEOF'\''
import json, os, sys, time, urllib.request

m8, m4, out_p = sys.argv[1:4]
lease = os.environ.get("AILANG_RIG_LEASE", "").strip()
hdrs = {"Content-Type": "application/json"}
if lease and lease != "none":
    hdrs["X-Rig-Lease"] = lease
prompt = (
    "## Task\n\nWrite a complete AILANG module `bst_ops` implementing a purely functional integer Binary Search Tree "
    "(`Empty | Node(Tree, int, Tree)`) with `insert`, `contains`, `inorder`, `treeHeight`, `treeSum`, "
    "and `export func main() -> () ! {IO}` printing tests for inserting `[50, 30, 70, 20, 40, 60, 80]`."
)

def bench(tag):
    results = []
    for run_idx in range(2):
        body = json.dumps({
            "model": tag,
            "messages": [{"role": "user", "content": prompt}],
            "stream": False,
            "options": {"temperature": 0.0, "num_predict": 900, "num_ctx": 16384},
        }).encode("utf-8")
        req = urllib.request.Request("http://127.0.0.1:11434/api/chat", data=body, headers=hdrs)
        t0 = time.perf_counter()
        with urllib.request.urlopen(req, timeout=300) as resp:
            d = json.loads(resp.read().decode("utf-8"))
        wall = time.perf_counter() - t0
        ec = int(d.get("eval_count") or 0)
        ed = int(d.get("eval_duration") or 1)
        pec = int(d.get("prompt_eval_count") or 0)
        ped = int(d.get("prompt_eval_duration") or 1)
        msg = d.get("message") or {}
        txt = (msg.get("thinking") or "") + "\n" + (msg.get("content") or "")
        looped = any(txt[i:i+80].strip() and txt.count(txt[i:i+80]) >= 4 for i in range(0, max(0, len(txt)-80), 40))
        results.append({
            "run": run_idx + 1,
            "eval_count": ec,
            "decode_tps": round(ec / (ed / 1e9), 2),
            "prefill_tps": round(pec / (ped / 1e9), 2) if pec else 0.0,
            "wall_sec": round(wall, 2),
            "done_reason": d.get("done_reason"),
            "has_loop": looped,
            "has_module": "module bst_ops" in (msg.get("content") or ""),
        })
    return results

rep = {"mxfp8": bench(m8), "nvfp4": bench(m4)}
open(out_p, "w", encoding="utf-8").write(json.dumps(rep, indent=2))
print(json.dumps(rep, indent=2))
PYEOF
    else
      echo "[quant] ollama nvfp4 not supported for this architecture (see $P7D/nvfp4_create.log)"
    fi

    echo "[quant] running calibrated 4-bit MLX DWQ -> $DWQ_OUT"
    "$PY" -I tools/finetune/run_dwq_4bit.py \
      --bf16-model "$FUSED" \
      --base-multimodal "$BASE" \
      --mix-dir "$MIX_G2D" \
      --out-dir "$DWQ_OUT"

    if [ "${KEEP_FUSED:-1}" != "1" ]; then
      rm -rf "$FUSED"
      echo "[quant] removed temporary 22 GiB BF16 directory ($FUSED)"
    else
      echo "[quant] kept BF16 fused checkpoint at $FUSED for v1.1.0 HF publish"
    fi
  ' _ "$PY" "$BASE" "$P5_DIR" "$MIX_G2D" "$DWQ_OUT" "$NAME_MXFP8" "$NAME_NVFP4" "$P7D" >> "$LOG" 2>&1 || die "serve_and_quantize_g2d failed"
}

write_eval_models_yml(){
  local out_yml=$1
  python3 -I - "$REPO/internal/modelreg/models.yml" "$out_yml" "$NAME_MXFP8" "$NAME_NVFP4" <<'PYEOF'
import sys
src, out, m8, m4 = sys.argv[1:5]
s = open(src, encoding="utf-8").read()
entries = f"""
  motoko-g2d-mxfp8:
    api_name: "{m8}"
    provider: "ollama"
    default_thinking: "always_on"
    description: "AILANG 12B g2d-motoko (mxfp8) via motoko ollama_12b profile"
    env_var: ""
    agent_cli: "motoko"
    motoko_profile: "ollama_12b"
    agent_model_name: "ollama/{m8}"
    model_family: "gemma-4"
    max_output_tokens: 8192
    pricing:
      input_per_1k: 0.0
      output_per_1k: 0.0
    budgets:
      hard_timeout_secs: 480
  motoko-g2d-nvfp4:
    api_name: "{m4}"
    provider: "ollama"
    default_thinking: "always_on"
    description: "AILANG 12B g2d-motoko (nvfp4 4-bit) via motoko ollama_12b profile"
    env_var: ""
    agent_cli: "motoko"
    motoko_profile: "ollama_12b"
    agent_model_name: "ollama/{m4}"
    model_family: "gemma-4"
    max_output_tokens: 8192
    pricing:
      input_per_1k: 0.0
      output_per_1k: 0.0
    budgets:
      hard_timeout_secs: 480
  pi-g2d-mxfp8:
    api_name: "{m8}"
    provider: "ollama-rig"
    default_thinking: "always_on"
    description: "AILANG 12B g2d-motoko (mxfp8) via pi lean lane"
    env_var: ""
    agent_cli: "pi"
    agent_model_name: "ollama-rig/{m8}"
    model_family: "gemma-4"
    max_output_tokens: 8192
    pricing:
      input_per_1k: 0.0
      output_per_1k: 0.0
    budgets:
      hard_timeout_secs: 480
  ollama-g2d-mxfp8:
    api_name: "{m8}"
    provider: "ollama"
    default_thinking: "always_on"
    description: "AILANG 12B g2d-motoko (mxfp8) single-shot standard mode"
    env_var: ""
    model_family: "gemma-4"
    max_output_tokens: 8192
    pricing:
      input_per_1k: 0.0
      output_per_1k: 0.0
"""
k = s.index("\nmodels:\n") + len("\nmodels:\n")
open(out, "w", encoding="utf-8").write(s[:k] + entries + s[k:])
PYEOF

  # Ensure pi ~/.pi/agent/models.json knows $NAME_MXFP8 under ollama-rig
  python3 -I - "$NAME_MXFP8" <<'PYEOF'
import json, os, sys
m = sys.argv[1]
p = os.path.expanduser("~/.pi/agent/models.json")
if os.path.exists(p):
    d = json.load(open(p, encoding="utf-8"))
    prov = d.get("providers", {}).get("ollama-rig")
    if prov and m not in [x.get("id") for x in prov.get("models", [])]:
        tpl = dict(next(x for x in prov["models"] if str(x.get("id", "")).startswith("gemma4")))
        tpl["id"] = m
        if "name" in tpl:
            tpl["name"] = m
        prov["models"].append(tpl)
        json.dump(d, open(p, "w", encoding="utf-8"), indent=2)
PYEOF
}

ensure_motoko_shim(){
  if [ "${MOTOKO_ALLOW_TMP_FOR_TEST:-0}" != "1" ]; then
    case "$MOTOKO_REPO" in
      /tmp/*|/private/tmp/*)
        die "MOTOKO_REPO must be a durable directory (never /tmp, which wipes tool results): $MOTOKO_REPO"
        ;;
    esac
    case "$MOTOKO_SHIM_DIR" in
      /tmp/*|/private/tmp/*)
        die "MOTOKO_SHIM_DIR must live under durable run output (never /tmp): $MOTOKO_SHIM_DIR"
        ;;
    esac
  fi
  [ -x "$MOTOKO_REPO/scripts/run-agent.sh" ] || die "missing executable $MOTOKO_REPO/scripts/run-agent.sh"
  mkdir -p "$MOTOKO_SHIM_DIR"
  cat > "$MOTOKO_SHIM_DIR/motoko" <<EOF
#!/bin/bash
export MOTOKO_REPO="${MOTOKO_REPO}"
exec "${MOTOKO_REPO}/scripts/run-agent.sh" "\$@"
EOF
  chmod +x "$MOTOKO_SHIM_DIR/motoko"
}

ensure_motoko_catalog(){
  local active_model=${1:-$NAME_MXFP8}
  python3 -I - "$MOTOKO_REPO/.motoko/model-catalog.json" "$MOTOKO_REPO" "$NAME_MXFP8" "$NAME_NVFP4" "$active_model" <<'PYEOF'
import json, os, sys
p, mk_repo, m8, m4, act = sys.argv[1:6]
if os.path.exists(p):
    d = json.load(open(p, encoding="utf-8"))
    cl = d.setdefault("context_limits", {})
    tags = []
    for base_m in (m8, m4):
        if not base_m:
            continue
        tags.append(base_m)
        if ":" not in base_m:
            tags.append(f"{base_m}:latest")
    for m in tags:
        cl[f"ollama/{m}"] = 16384
    json.dump(d, open(p, "w", encoding="utf-8"), indent=2)
for prof in ("ollama_12b", "ailang_only_12b"):
    cp = os.path.join(mk_repo, ".motoko", "config", prof, "compaction_ai.json")
    if os.path.exists(cp):
        cd = json.load(open(cp, encoding="utf-8"))
        cd["model"] = f"ollama/{act}"
        cd["threshold_pct"] = 55
        cd["keep_recent"] = 4
        json.dump(cd, open(cp, "w", encoding="utf-8"), indent=2)
PYEOF
}

snapshot_motoko_sessions(){
  local snapshot_file=$1
  local log_dir="$MOTOKO_REPO/.motoko/logfile"
  python3 -I - "$log_dir" "$snapshot_file" <<'PYEOF'
import glob, json, os, sys
log_dir, out_p = sys.argv[1:3]
snap = {}
if os.path.isdir(log_dir):
    for p in glob.glob(os.path.join(log_dir, "session_*.jsonl")):
        try:
            st = os.stat(p)
            snap[os.path.basename(p)] = [st.st_size, st.st_mtime_ns]
        except OSError:
            continue
with open(out_p, "w", encoding="utf-8") as fh:
    json.dump(snap, fh)
PYEOF
}

bank_motoko_sessions(){
  local out_dir=$1
  local snapshot_file=$2
  local sess_dir="$out_dir/sessions"
  local log_dir="$MOTOKO_REPO/.motoko/logfile"
  mkdir -p "$sess_dir"

  local copied_list="$out_dir/.banked_sessions.list"
  python3 -I - "$log_dir" "$snapshot_file" "$sess_dir" "$copied_list" <<'PYEOF'
import glob, json, os, shutil, sys
log_dir, snapshot_file, sess_dir, list_out = sys.argv[1:5]
before = {}
if os.path.isfile(snapshot_file):
    try:
        before = json.load(open(snapshot_file, encoding="utf-8"))
        if not isinstance(before, dict):
            before = {}
    except ValueError:
        before = {}
banked = []
if os.path.isdir(log_dir):
    for src in sorted(glob.glob(os.path.join(log_dir, "session_*.jsonl"))):
        try:
            st = os.stat(src)
            base = os.path.basename(src)
            prev = before.get(base)
            if prev != [st.st_size, st.st_mtime_ns]:
                dst = os.path.join(sess_dir, base)
                shutil.copy2(src, dst)
                banked.append(dst)
        except OSError:
            continue
with open(list_out, "w", encoding="utf-8") as fh:
    for p in banked:
        fh.write(p + "\n")
PYEOF

  local banked_count=0
  local imported_count=0
  if [ -f "$copied_list" ]; then
    while IFS= read -r spath || [ -n "$spath" ]; do
      [ -n "$spath" ] || continue
      banked_count=$((banked_count + 1))
      if ailang chains import-motoko "$spath" >> "$LOG" 2>&1; then
        imported_count=$((imported_count + 1))
      else
        log "warn: ailang chains import-motoko failed for $spath"
      fi
    done < "$copied_list"
    rm -f "$copied_list"
  fi
  rm -f "$snapshot_file"

  local total_present
  total_present=$(python3 -I -c "import glob,os,sys; print(len(glob.glob(os.path.join(sys.argv[1], 'session_*.jsonl'))))" "$sess_dir")
  log "banked $banked_count motoko session JSONLs ($total_present total in $sess_dir); imported $imported_count via ailang chains import-motoko"
  [ "$total_present" -gt 0 ] || die "no motoko session JSONLs banked in $sess_dir (Clause 1/3 tool-result banking prerequisite)"
}

stage_eval_motoko_core(){
  ensure_motoko_shim
  write_eval_models_yml "$P7D/models.g2d.yml"
  ensure_motoko_catalog "$NAME_MXFP8"
  local held_core
  held_core=$(python3 -I -c "import json; print(','.join(json.load(open('tools/finetune/heldout.json'))['core']))")
  local out_dir="$P7D/eval_g2d_motoko_ollama12b"
  mkdir -p "$out_dir"
  local marker="$out_dir/.motoko_run_snapshot.json"
  snapshot_motoko_sessions "$marker"
  log "running 2x12 Held-Out Core in Motoko (ollama_12b, MOTOKO_REPO=$MOTOKO_REPO) -> $out_dir"
  env PATH="$MOTOKO_SHIM_DIR:$PATH" \
      MOTOKO_REPO="$MOTOKO_REPO" \
      AILANG_MODELS_PATH="$P7D/models.g2d.yml" \
      AILANG_EVAL_TRAPS_CARD=off \
      ailang eval-suite --agent --no-canary --models motoko-g2d-mxfp8 \
      --benchmarks "$held_core" --langs ailang --trials 2 --parallel 1 --skip-existing \
      --prompt-version ft-compact-v1 --output "$out_dir" >> "$LOG" 2>&1 || die "eval_motoko_core failed"
  bank_motoko_sessions "$out_dir" "$marker"

  # If nvfp4 passed the loop check cleanly, also run 1x12 Held-Out Core on nvfp4 to measure end-to-end agent speedup!
  if python3 -I -c "import json,sys; d=json.load(open('$P7D/ollama_quant_bench.json')); sys.exit(0 if not any(r['has_loop'] for r in d['nvfp4']) and any(r['has_module'] for r in d['nvfp4']) else 1)" 2>/dev/null; then
    ensure_motoko_catalog "$NAME_NVFP4"
    local out_nv="$P7D/eval_g2d_motoko_nvfp4"
    mkdir -p "$out_nv"
    local nv_marker="$out_nv/.motoko_run_snapshot.json"
    snapshot_motoko_sessions "$nv_marker"
    log "nvfp4 verified clean; running 1x12 Held-Out Core speed arm -> $out_nv"
    env PATH="$MOTOKO_SHIM_DIR:$PATH" \
        MOTOKO_REPO="$MOTOKO_REPO" \
        AILANG_MODELS_PATH="$P7D/models.g2d.yml" \
        AILANG_EVAL_TRAPS_CARD=off \
        ailang eval-suite --agent --no-canary --models motoko-g2d-nvfp4 \
        --benchmarks "$held_core" --langs ailang --trials 1 --parallel 1 --skip-existing \
        --prompt-version ft-compact-v1 --output "$out_nv" >> "$LOG" 2>&1 || log "warn: nvfp4 speed arm exited non-zero"
    bank_motoko_sessions "$out_nv" "$nv_marker"
    ensure_motoko_catalog "$NAME_MXFP8"
  fi
}

stage_eval_pi_core(){
  write_eval_models_yml "$P7D/models.g2d.yml"
  local held_core
  held_core=$(python3 -I -c "import json; print(','.join(json.load(open('tools/finetune/heldout.json'))['core']))")
  local out_dir="$P7D/eval_g2d_pi_core"
  local ext="$REPO/tools/pi-extensions/eval-ailang-12b.ts"
  log "running 2x12 Held-Out Core in pi on AILANG v1.0.0 (with symmetric eval-ailang-12b.ts) -> $out_dir"
  env AILANG_MODELS_PATH="$P7D/models.g2d.yml" \
      AILANG_EVAL_TRAPS_CARD=off \
      AILANG_PI_EXTRA_EXT="$ext" \
      PI_AILANG_CHECK_OK=1 \
      ailang eval-suite --agent --no-canary --models pi-g2d-mxfp8 \
      --benchmarks "$held_core" --langs ailang --trials 2 --parallel 1 --skip-existing \
      --tool-policy lean --prompt-version ft-compact-v1 --output "$out_dir" >> "$LOG" 2>&1 || die "eval_pi_core failed"
}

stage_eval_standard_core(){
  write_eval_models_yml "$P7D/models.g2d.yml"
  local held_core
  held_core=$(python3 -I -c "import json; print(','.join(json.load(open('tools/finetune/heldout.json'))['core']))")
  local out_dir="$P7D/eval_g2d_standard_core"
  log "running 2x12 Held-Out Core Standard Mode regression check -> $out_dir"
  env AILANG_MODELS_PATH="$P7D/models.g2d.yml" \
      ailang eval-suite --models ollama-g2d-mxfp8 \
      --benchmarks "$held_core" --langs ailang --trials 2 --parallel 1 --skip-existing \
      --prompt-version ft-compact-v1 --output "$out_dir" >> "$LOG" 2>&1 || die "eval_standard_core failed"
}

if [ "${1:-}" = "--lib-only" ]; then
  return 0 2>/dev/null || exit 0
fi
ALL_STAGES=(train_g2d serve_and_quantize_g2d eval_motoko_core eval_pi_core eval_standard_core)
STAGES=("${@:-${ALL_STAGES[@]}}")
[ "$#" -eq 0 ] && STAGES=("${ALL_STAGES[@]}")

for s in "${STAGES[@]}"; do
  [ -f "$P7D/state/$s.done" ] && { log "skip $s (done)"; continue; }
  log "STAGE $s START"
  if [[ "$s" == eval_* ]]; then
    with_gpu_lock "finetune-g2d-$s" /bin/bash -c "source tools/finetune/run_g2d_motoko.sh --lib-only && stage_$s" || die "$s failed"
  else
    "stage_$s"
  fi
  mark "$s"
done
log "g2d-motoko runner finished: ${STAGES[*]}"
