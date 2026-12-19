#!/usr/bin/env bash
# Gate-4 Qwen4-35B-A3B smoke harness:
#   cloud-smoke <dataset_dir> <out_dir>           1x80GB verify-only + 100-step QLoRA + export
#   rig-verify  <model_tag_or_gguf> [ollama_bin]  isolated :11439 (NUM_PARALLEL=4) loop/tool/4-stream gate
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="${REPO:-$(cd "$SCRIPT_DIR/../.." && pwd)}"
PY="${PY:-python3}"

usage() {
  cat >&2 <<'EOF'
Usage:
  gate4_qwen4_smoke.sh cloud-smoke <dataset_dir> <out_dir>
  gate4_qwen4_smoke.sh rig-verify <model_tag_or_gguf> [ollama_bin]
EOF
  exit 2
}

cmd_cloud_smoke() {
  local dataset_dir="${1:-}" out_dir="${2:-}"
  [ -n "$dataset_dir" ] && [ -n "$out_dir" ] || usage
  [ -f "$dataset_dir/train.jsonl" ] || { echo "FATAL: missing $dataset_dir/train.jsonl" >&2; exit 1; }
  mkdir -p "$out_dir"

  local base_model="${BASE_MODEL:-Qwen/Qwen4-35B-A3B}"
  local max_steps="${MAX_STEPS:-100}"
  local max_seq_len="${MAX_SEQ_LENGTH:-16384}"
  local lora_rank="${LORA_RANK:-32}"
  local lora_alpha="${LORA_ALPHA:-64}"
  local lr="${LR:-2e-5}"
  local merged_dir="$out_dir/merged"

  echo "[gate4 cloud-smoke] Step 1/3: CPU mask parity + token budget audit ($dataset_dir)"
  "$PY" "$SCRIPT_DIR/qwen4_sft.py" \
    --mode verify-only \
    --dataset "$dataset_dir" \
    --max-seq-length "$max_seq_len" \
    --report-out "$out_dir/mask_audit_report.json"

  echo "[gate4 cloud-smoke] Step 2/3: ${max_steps}-step QLoRA smoke on $base_model (seq=$max_seq_len, rank=$lora_rank)"
  local extra_args=()
  if [ "${USE_UNSLOTH:-0}" = "1" ]; then
    extra_args+=(--use-unsloth)
  fi
  "$PY" "$SCRIPT_DIR/qwen4_sft.py" \
    --mode train \
    --base-model "$base_model" \
    --dataset "$dataset_dir" \
    --output-dir "$out_dir" \
    --max-steps "$max_steps" \
    --max-seq-length "$max_seq_len" \
    --lora-rank "$lora_rank" \
    --lora-alpha "$lora_alpha" \
    --learning-rate "$lr" \
    --export-merged-dir "$merged_dir" \
    ${extra_args[@]+"${extra_args[@]}"}

  local gguf_out=""
  if [ -n "${CONVERT_HF_TO_GGUF:-}" ] && [ -f "${CONVERT_HF_TO_GGUF}" ] && [ -d "$merged_dir" ]; then
    gguf_out="$out_dir/qwen4-35b-a3b-smoke-bf16.gguf"
    echo "[gate4 cloud-smoke] Step 3/3: converting merged BF16 to GGUF ($gguf_out)"
    "$PY" "$CONVERT_HF_TO_GGUF" "$merged_dir" --outfile "$gguf_out" --outtype bf16
  else
    echo "[gate4 cloud-smoke] Step 3/3: adapter & merged BF16 checkpoint ready (set CONVERT_HF_TO_GGUF to emit .gguf directly)"
  fi

  echo ""
  echo "=== Gate-4 Cloud Smoke Download Artifacts ==="
  echo "  Mask audit report : $out_dir/mask_audit_report.json"
  echo "  Train summary JSON: $out_dir/train_summary.json"
  echo "  Loss history JSONL: $out_dir/loss_log.jsonl"
  echo "  LoRA adapter dir  : $out_dir/adapter"
  echo "  Fused BF16 dir    : $merged_dir"
  if [ -n "$gguf_out" ]; then
    echo "  GGUF artifact     : $gguf_out"
  fi
  echo "Next on Studio rig: tools/finetune/gate4_qwen4_smoke.sh rig-verify <model_tag_or_gguf> [ollama_bin]"
}

cmd_rig_verify() {
  local target="${1:-}"
  local ollama_bin="${2:-${OLLAMA_BIN:-ollama}}"
  [ -n "$target" ] || usage

  local port="${GATE4_PORT:-11439}"
  local num_ctx="${NUM_CTX:-16384}"
  local log_dir="${GATE4_LOG_DIR:-/tmp/gate4-qwen4-smoke}"
  local report_path="${GATE4_REPORT:-$log_dir/rig_verify_report.json}"
  mkdir -p "$log_dir"

  command -v "$ollama_bin" >/dev/null 2>&1 || [ -x "$ollama_bin" ] || {
    echo "FATAL: ollama binary not found or not executable: $ollama_bin" >&2
    exit 1
  }

  local ver_raw
  ver_raw=$("$ollama_bin" --version 2>&1 || true)
  echo "[gate4 rig-verify] binary=$ollama_bin ($ver_raw)"
  "$PY" - "$ver_raw" "${REQUIRE_OLLAMA_04021:-0}" <<'PYEOF'
import re, sys
raw, strict = sys.argv[1], sys.argv[2] == "1"
m = re.search(r"(\d+)\.(\d+)\.(\d+)", raw)
if m:
    ver = tuple(int(x) for x in m.groups())
    if ver < (0, 40, 21):
        msg = f"ollama version {'.'.join(map(str, ver))} < 0.40.21 (needed for qwen4_moe / #20402)"
        if strict:
            raise SystemExit("FATAL: " + msg)
        print("WARNING:", msg, file=sys.stderr)
PYEOF

  local model_tag="$target" models_dir="${GATE4_OLLAMA_MODELS:-}" modelfile=""
  if [ -e "$target" ]; then
    local abs_target
    abs_target="$(cd "$(dirname "$target")" && pwd)/$(basename "$target")"
    models_dir="${models_dir:-$log_dir/ollama_models}"
    mkdir -p "$models_dir"
    model_tag="${GATE4_MODEL_TAG:-qwen4-35b-a3b-gate4-smoke}"
    modelfile="$log_dir/Modelfile"
    cat > "$modelfile" <<EOF
FROM $abs_target
PARAMETER num_ctx $num_ctx
PARAMETER temperature 1.0
PARAMETER top_p 0.95
PARAMETER top_k 20
EOF
  fi

  # Acquire cooperative rig lock; leave system Ollama (11434/11435) completely untouched.
  source "$REPO/tools/launchd/rig-lock.sh"
  rig_lock_request_yield "gate4-qwen4-smoke" 1800 || true
  rig_lock_acquire wait "gate4-qwen4-smoke" || { echo "FATAL: rig_lock_acquire failed" >&2; exit 1; }
  rig_lock_clear_yield "gate4-qwen4-smoke"

  local osrv="" hb=""
  cleanup_rig() {
    kill "${osrv:-}" "${hb:-}" 2>/dev/null || true
    wait "${osrv:-}" 2>/dev/null || true
    rig_lock_release_owned
  }
  trap cleanup_rig EXIT INT TERM

  ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
  hb=$!

  local serve_env=(
    "OLLAMA_HOST=127.0.0.1:${port}"
    "OLLAMA_NUM_PARALLEL=4"
    "OLLAMA_CONTEXT_LENGTH=${num_ctx}"
    "OLLAMA_FLASH_ATTENTION=1"
    "OLLAMA_KV_CACHE_TYPE=q8_0"
    "OLLAMA_MAX_LOADED_MODELS=1"
    "OLLAMA_KEEP_ALIVE=15m"
  )
  if [ -n "$models_dir" ]; then
    serve_env+=("OLLAMA_MODELS=$models_dir")
  fi

  env "${serve_env[@]}" "$ollama_bin" serve > "$log_dir/ollama_${port}.log" 2>&1 &
  osrv=$!

  local ready=0
  for _ in $(seq 1 30); do
    if curl -sf "http://127.0.0.1:${port}/api/tags" >/dev/null 2>&1; then
      ready=1
      break
    fi
    sleep 1
  done
  [ "$ready" = "1" ] || { echo "FATAL: isolated ollama on 127.0.0.1:${port} did not become ready" >&2; exit 1; }

  if [ -n "$modelfile" ]; then
    echo "[gate4 rig-verify] creating isolated tag $model_tag on 127.0.0.1:${port}..."
    env "${serve_env[@]}" "$ollama_bin" create "$model_tag" -f "$modelfile" > "$log_dir/ollama_create.log" 2>&1
  fi

  local sys_prompt_file="$REPO/prompts/ft-compact-v1.md"
  "$PY" -I - "$model_tag" "$port" "$num_ctx" "$sys_prompt_file" "$report_path" <<'PYEOF'
import concurrent.futures, json, os, sys, time, urllib.request

model_tag, port, num_ctx_s, sys_file, report_path = sys.argv[1:6]
num_ctx = int(num_ctx_s)
base_url = f"http://127.0.0.1:{port}"
if os.path.isfile(sys_file):
    with open(sys_file, encoding="utf-8") as fh:
        sys_prompt = fh.read()
else:
    sys_prompt = "You write clean AILANG code."

def post_chat(payload, stream=False, timeout=300):
    req = urllib.request.Request(
        f"{base_url}/api/chat",
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        if not stream:
            return json.loads(resp.read().decode("utf-8"))
        chunks = []
        last = {}
        for raw in resp:
            line = raw.decode("utf-8").strip()
            if not line:
                continue
            obj = json.loads(line)
            msg = obj.get("message") or {}
            if msg.get("thinking") or msg.get("content"):
                chunks.append((msg.get("thinking") or "") + (msg.get("content") or ""))
            if obj.get("done"):
                last = obj
        return {"text": "".join(chunks), "eval_count": int(last.get("eval_count") or 0), "done": bool(last.get("done"))}

# 1. Greedy temp=0.0 BST contract loop gate (matches run_g2d_motoko.sh)
bst_prompt = (
    "## Task\n\nWrite a complete AILANG module `bst_ops` implementing a purely functional integer Binary Search Tree "
    "(`Empty | Node(Tree, int, Tree)`) with `insert`, `contains`, `inorder`, `treeHeight` with `ensures { result >= 0 }`, "
    "`treeSum`, and `export func main() -> () ! {IO}` printing tests for inserting `[50, 30, 70, 20, 40, 60, 80]`."
)
t0 = time.perf_counter()
bst_res = post_chat({
    "model": model_tag,
    "messages": [{"role": "system", "content": sys_prompt}, {"role": "user", "content": bst_prompt}],
    "stream": False,
    "options": {"temperature": 0.0, "num_predict": 900, "num_ctx": num_ctx},
})
bst_wall = time.perf_counter() - t0
bst_msg = bst_res.get("message") or {}
bst_full = (bst_msg.get("thinking") or "") + "\n" + (bst_msg.get("content") or "")
has_loop = any(bst_full[i:i+80].strip() and bst_full.count(bst_full[i:i+80]) >= 4 for i in range(0, max(0, len(bst_full)-80), 40))
has_module = "module bst_ops" in (bst_msg.get("content") or "")
bst_gate = {
    "eval_count": int(bst_res.get("eval_count") or 0),
    "wall_sec": round(bst_wall, 2),
    "has_loop": has_loop,
    "has_module": has_module,
    "pass": (not has_loop) and has_module,
}

# 2. Native tool-call JSON check
tools = [
    {"type": "function", "function": {"name": "ReadFile", "description": "Read a file",
     "parameters": {"type": "object", "properties": {"path": {"type": "string"}}, "required": ["path"]}}},
    {"type": "function", "function": {"name": "EditFile", "description": "Edit a file",
     "parameters": {"type": "object", "properties": {"path": {"type": "string"}}, "required": ["path"]}}},
]
tc_res = post_chat({
    "model": model_tag,
    "messages": [{"role": "system", "content": sys_prompt}, {"role": "user", "content": "Read packages/json_schema/validator.ail first before editing it."}],
    "tools": tools,
    "stream": False,
    "options": {"temperature": 0.0, "num_predict": 512, "num_ctx": num_ctx},
})
tool_calls = (tc_res.get("message") or {}).get("tool_calls") or []
valid_tc = len(tool_calls) > 0
for tc in tool_calls:
    fn = tc.get("function") or {}
    args = fn.get("arguments")
    if not fn.get("name"):
        valid_tc = False
    elif isinstance(args, str):
        try:
            json.loads(args)
        except json.JSONDecodeError:
            valid_tc = False
    elif not isinstance(args, dict):
        valid_tc = False
tool_gate = {"tool_call_count": len(tool_calls), "valid_json": valid_tc, "pass": valid_tc}

# 3. 4-way concurrent stream stability test (#20402 regression gate)
stream_tasks = [
    "Write a minimal AILANG module `m1` with `export pure func add(a: int, b: int) -> int = a + b`.",
    "Write a minimal AILANG module `m2` with `export pure func mul(a: int, b: int) -> int = a * b`.",
    "Write a minimal AILANG module `m3` with `export pure func maxInt(a: int, b: int) -> int`.",
    "Write a minimal AILANG module `m4` with `export pure func absInt(x: int) -> int`.",
]
def run_stream(idx):
    st0 = time.perf_counter()
    r = post_chat({
        "model": model_tag,
        "messages": [{"role": "system", "content": sys_prompt}, {"role": "user", "content": stream_tasks[idx]}],
        "stream": True,
        "options": {"temperature": 0.2, "num_predict": 256, "num_ctx": num_ctx, "seed": 100 + idx},
    }, stream=True)
    return {"stream": idx, "wall_sec": round(time.perf_counter() - st0, 2), **r, "ok": bool(r["done"] and r["eval_count"] > 0)}

t_par = time.perf_counter()
with concurrent.futures.ThreadPoolExecutor(max_workers=4) as ex:
    streams = list(ex.map(run_stream, range(4)))
par_wall = time.perf_counter() - t_par
tot_tok = sum(s["eval_count"] for s in streams)
par_gate = {
    "streams": streams,
    "wall_sec": round(par_wall, 2),
    "total_tokens": tot_tok,
    "aggregate_tok_per_s": round(tot_tok / max(0.01, par_wall), 2),
    "pass": all(s["ok"] for s in streams),
}

report = {
    "model": model_tag,
    "port": int(port),
    "bst_loop_gate": bst_gate,
    "tool_call_gate": tool_gate,
    "parallel_4stream_gate": par_gate,
    "overall_pass": bst_gate["pass"] and tool_gate["pass"] and par_gate["pass"],
}
with open(report_path, "w", encoding="utf-8") as fh:
    json.dump(report, fh, indent=2)
print(json.dumps(report, indent=2))
if not report["overall_pass"]:
    raise SystemExit(1)
PYEOF

  echo "=== Isolated :${port} VRAM Report (ollama ps) ==="
  env "${serve_env[@]}" "$ollama_bin" ps || true
  echo "Rig verify report saved to: $report_path"
}

subcmd="${1:-}"
[ -n "$subcmd" ] || usage
shift
case "$subcmd" in
  cloud-smoke) cmd_cloud_smoke "$@" ;;
  rig-verify)  cmd_rig_verify "$@" ;;
  *)           usage ;;
esac
