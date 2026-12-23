#!/usr/bin/env bash
# base_model_entry_gate.sh — Symbiosis Clause 5 untrained base-model entry test & anchored ELO runner.
#
# Evaluates a candidate fine-tune base model (default: inkling-2-mini) against the
# incumbent untrained base (gemma4:12b-mxfp8) under Clause 5 / D-3 / D-7:
#   1. Enforces durable non-/tmp paths for OUT_DIR, INCUMBENT_DIR, and MOTOKO_REPO
#      (Clause 1 Fault 3b: never /tmp so motoko session_*.jsonl logs survive reboot).
#   2. Probes local MLX LoRA looped-MoE trainability (`mlx_lm.models`, `LoRASwitchLinear`,
#      3-pass shared-weight loop gradient unroll) with zero network or GPU training.
#   3. Acquires `rig.lock` (`symbiosis-clause5-base-watch`) with operator yield enabled.
#   4. Verifies local Ollama model availability, measures real resident VRAM (`/api/ps`),
#      and runs a fast 3-turn shared-prefix `/api/chat` probe (~2.4k-token AILANG prefix)
#      to check whether the 2026-11-25 `ollama 0.40.17` 23/32 MLX prefix-cache miss is
#      resolved on the rig's current Ollama build.
#   5. Runs Held-Out Core (`2 x 12 = 24` trials, `tools/finetune/heldout.json` `.core`)
#      through `motoko` (`motoko_profile: "ollama"`) SOLO (`--parallel 1`, one model at
#      a time on the GPU — rolling-ELO / memory-bandwidth rule):
#        - Incumbent control: `motoko-local-gemma4-12b` (reused if already banked in
#          INCUMBENT_DIR unless `--rerun-incumbent` is passed)
#        - Candidate arm:     `motoko-local-inkling-2-mini`
#      Archives every newly produced `session_*.jsonl` into `<arm>/motoko_sessions/` with
#      SHA-256 `manifest.json` and imports each via `ailang chains import-motoko`.
#   6. Synthesizes `ailang eval-paired --wire=false --json` + deterministic 400-epoch
#      `anchor_v1` anchored ELO placement via `tools/symbiosis_base_watch/main.ail`
#      (`--caps IO,FS,Env`, D-6) into Markdown + JSON reports.
#
# Usage:
#   # Full attended Clause 5 entry test + Motoko Held-Out Core placement on the rig:
#   MOTOKO_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}" \
#     tools/finetune/base_model_entry_gate.sh \
#     --candidate inkling-2-mini \
#     --bank-md design_docs/planned/v1_1_0/m-symbiosis-clause5-inkling2mini-placement.md \
#     --bank-json .ailang/state/symbiosis/clause5_inkling2mini.json
#
#   # Fast 30s preflight only (MLX LoRA check + Ollama 3-turn prefix-cache & VRAM probe):
#   tools/finetune/base_model_entry_gate.sh --candidate inkling-2-mini --probes-only

set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO"

CANDIDATE_ID="inkling-2-mini"
MANIFEST="tools/finetune/symbiosis_base_candidates.json"
HELDOUT_JSON="tools/finetune/heldout.json"
ANCHOR_JSON="pkg/evalsuite/eval_harness/anchor_v1.json"
MODELS_YML="internal/modelreg/models.yml"
TRIALS="${SYMBIOSIS_CLAUSE5_TRIALS:-2}"
MOTOKO_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}"
INCUMBENT_DIR="${SYMBIOSIS_INCUMBENT_DIR:-$HOME/models/finetune/baselines/gemma4-12b-untrained-motoko-core}"
STAMP_UTC="$(date -u +%Y%m%dT%H%M%SZ)"
OUT_DIR="${SYMBIOSIS_CLAUSE5_OUT_DIR:-$HOME/models/finetune/clause5_runs/${CANDIDATE_ID}_${STAMP_UTC}}"
OUT_DIR_EXPLICIT=0
AILANG_BIN="${AILANG_BIN:-}"
MLX_PYTHON="${SYMBIOSIS_MLX_PYTHON:-$HOME/models/finetune/.venv/bin/python}"
OLLAMA_URL="${SYMBIOSIS_OLLAMA_URL:-http://127.0.0.1:11434}"
OLLAMA_BIN="${SYMBIOSIS_OLLAMA_BIN:-ollama}"
BANK_MD=""
BANK_JSON=""
PROBES_ONLY=0
ABORT_ON_PREFIX_MISS=0
RERUN_INCUMBENT=0
SKIP_RIG_LOCK="${SYMBIOSIS_SKIP_RIG_LOCK:-0}"

die() { echo "[clause5-entry-gate] ERROR: $*" >&2; exit 2; }
log() { echo "[clause5-entry-gate $(date -u +%H:%M:%SZ)] $*"; }

while [ $# -gt 0 ]; do
  case "$1" in
    --candidate) CANDIDATE_ID="$2"; shift 2 ;;
    --manifest) MANIFEST="$2"; shift 2 ;;
    --heldout) HELDOUT_JSON="$2"; shift 2 ;;
    --anchor-json) ANCHOR_JSON="$2"; shift 2 ;;
    --trials) TRIALS="$2"; shift 2 ;;
    --motoko-repo) MOTOKO_REPO="$2"; shift 2 ;;
    --incumbent-dir) INCUMBENT_DIR="$2"; shift 2 ;;
    --out-dir) OUT_DIR="$2"; OUT_DIR_EXPLICIT=1; shift 2 ;;
    --ailang-bin) AILANG_BIN="$2"; shift 2 ;;
    --mlx-python) MLX_PYTHON="$2"; shift 2 ;;
    --ollama-url) OLLAMA_URL="$2"; shift 2 ;;
    --ollama-bin) OLLAMA_BIN="$2"; shift 2 ;;
    --bank-md) BANK_MD="$2"; shift 2 ;;
    --bank-json) BANK_JSON="$2"; shift 2 ;;
    --probes-only) PROBES_ONLY=1; shift ;;
    --abort-on-prefix-miss) ABORT_ON_PREFIX_MISS=1; shift ;;
    --rerun-incumbent) RERUN_INCUMBENT=1; shift ;;
    -h|--help)
      sed -n '2,37p' "${BASH_SOURCE[0]}"
      exit 0
      ;;
    *)
      die "unknown flag: $1"
      ;;
  esac
done

if [ "$OUT_DIR_EXPLICIT" = "0" ] && [ -z "${SYMBIOSIS_CLAUSE5_OUT_DIR:-}" ]; then
  OUT_DIR="$HOME/models/finetune/clause5_runs/${CANDIDATE_ID}_${STAMP_UTC}"
fi

assert_durable_path() {
  local label=$1
  local target=$2
  if [ "${SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR:-0}" = "1" ]; then
    return 0
  fi
  [ -n "$target" ] || die "$label must be non-empty"
  case "$target" in
    /tmp|/tmp/*|/private/tmp|/private/tmp/*|/var/folders/*|/private/var/folders/*)
      die "$label ($target) points to an ephemeral temp directory; Symbiosis requires durable storage so motoko session_*.jsonl logs and placement reports survive reboot"
      ;;
  esac
  if [ -n "${TMPDIR:-}" ]; then
    local clean_tmp="${TMPDIR%/}"
    case "$target" in
      "$clean_tmp"|"$clean_tmp"/*)
        die "$label ($target) is inside TMPDIR ($clean_tmp); choose a durable path outside TMPDIR"
        ;;
    esac
  fi
}

resolve_ailang_bin() {
  if [ -n "$AILANG_BIN" ]; then
    [ -x "$AILANG_BIN" ] || die "--ailang-bin ($AILANG_BIN) is not executable"
    return 0
  fi
  if [ -x "$REPO/bin/ailang" ]; then
    AILANG_BIN="$REPO/bin/ailang"
  elif command -v ailang >/dev/null 2>&1; then
    AILANG_BIN="$(command -v ailang)"
  else
    log "building ./bin/ailang from working tree..."
    make -C "$REPO" build >/dev/null
    AILANG_BIN="$REPO/bin/ailang"
  fi
}

acquire_gpu_lock_if_needed() {
  if [ "$SKIP_RIG_LOCK" = "1" ]; then
    return 0
  fi
  # shellcheck source=tools/launchd/rig-lock.sh
  source "$REPO/tools/launchd/rig-lock.sh"
  export AILANG_RIG_YIELD_TO_OPERATOR=1
  rig_lock_request_yield "symbiosis-clause5-base-watch" 1800 || true
  rig_lock_acquire wait "symbiosis-clause5-base-watch" || die "failed acquiring rig.lock"
  rig_lock_clear_yield "symbiosis-clause5-base-watch"
  trap 'rig_lock_release_owned' EXIT
}

archive_and_import_sessions() {
  local run_root=$1
  local stamp_file=$2
  local log_dir="$MOTOKO_REPO/.motoko/logfile"
  [ -d "$log_dir" ] || die "missing motoko logfile directory: $log_dir"
  local dest_dir="$run_root/motoko_sessions"
  mkdir -p "$dest_dir"

  local archived=0
  local imported=0
  while IFS= read -r -d '' f; do
    local base
    base="$(basename "$f")"
    cp "$f" "$dest_dir/$base"
    archived=$((archived + 1))
    if "$AILANG_BIN" chains import-motoko "$dest_dir/$base" >/dev/null 2>&1; then
      imported=$((imported + 1))
    else
      log "WARN: ailang chains import-motoko failed on $dest_dir/$base"
    fi
  done < <(find "$log_dir" -maxdepth 1 -name 'session_*.jsonl' -newer "$stamp_file" -print0 | sort -z)

  python3 -I - "$dest_dir" "$archived" "$imported" <<'PYEOF'
import glob, hashlib, json, os, sys
dest, arch_n, imp_n = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
files = []
for p in sorted(glob.glob(os.path.join(dest, "session_*.jsonl"))):
    with open(p, "rb") as fh:
        b = fh.read()
    files.append({
        "file": os.path.basename(p),
        "bytes": len(b),
        "sha256": hashlib.sha256(b).hexdigest(),
    })
manifest = {
    "schema": "ailang.symbiosis.motoko_sessions_manifest/v1",
    "new_sessions_archived": arch_n,
    "chains_imported": imp_n,
    "total_sessions_in_dir": len(files),
    "sessions": files,
}
with open(os.path.join(dest, "manifest.json"), "w", encoding="utf-8") as out:
    json.dump(manifest, out, indent=2)
    out.write("\n")
PYEOF
  [ "$archived" -gt 0 ] || die "0 motoko session_*.jsonl logs were archived into $dest_dir (fault 3b guard)"
  ARCHIVED_COUNT="$archived"
}

run_solo_motoko_core_arm() {
  local model_id=$1
  local target_root=$2
  assert_durable_path "target_root" "$target_root"
  assert_durable_path "MOTOKO_REPO" "$MOTOKO_REPO"
  [ -d "$MOTOKO_REPO" ] || die "MOTOKO_REPO does not exist: $MOTOKO_REPO"

  local eval_dir="$target_root/eval"
  mkdir -p "$eval_dir" "$target_root/motoko_sessions"
  local stamp_file="$target_root/.session_stamp"
  touch "$stamp_file"
  sleep "${SYMBIOSIS_STAMP_SLEEP_SEC:-1}"

  local held_core
  held_core="$(python3 -I - "$HELDOUT_JSON" <<'PYEOF'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(",".join(json.load(f)["core"]))
PYEOF
)"

  log "running SOLO Held-Out Core (${TRIALS} trials x 12 tasks, --parallel 1) via $model_id -> $eval_dir"
  MOTOKO_REPO="$MOTOKO_REPO" AILANG_MODELS_PATH="$REPO/$MODELS_YML" \
    "$AILANG_BIN" eval-suite \
    --agent \
    --no-canary \
    --models "$model_id" \
    --benchmarks "$held_core" \
    --langs ailang \
    --trials "$TRIALS" \
    --parallel 1 \
    --seed 42 \
    --output "$eval_dir"

  archive_and_import_sessions "$target_root" "$stamp_file"
  log "archived $ARCHIVED_COUNT motoko session(s) -> $target_root/motoko_sessions"
}

probe_mlx_lora_capability() {
  local out_json=$1
  local py_bin="python3"
  if [ -x "$MLX_PYTHON" ]; then
    py_bin="$MLX_PYTHON"
  fi
  log "probing local MLX LoRA looped-MoE capability via $py_bin -> $out_json"
  "$py_bin" -I - "$MANIFEST" "$CANDIDATE_ID" "$out_json" <<'PYEOF'
import importlib, json, pkgutil, sys

manifest_p, cand_id, out_p = sys.argv[1:4]
with open(manifest_p, encoding="utf-8") as f:
    manifest = json.load(f)
cand = next((c for c in manifest.get("candidates", []) if c.get("candidate_id") == cand_id), None)
if cand is None:
    raise SystemExit(f"candidate {cand_id!r} not in {manifest_p}")

expected_types = [t.lower() for t in cand.get("mlx_expected_model_types", [])]
res = {
    "mlx_lm_version": "not_installed",
    "model_type_supported": False,
    "matched_arch_module": "",
    "lora_switch_linear_present": False,
    "loop_shared_weight_grad_ok": False,
    "ollama_create_arch_supported": False,
    "mlx_server_supported": False,
    "notes": "",
}
notes = []
try:
    import mlx_lm
    import mlx_lm.models as mlx_models
    res["mlx_lm_version"] = getattr(mlx_lm, "__version__", "installed")
    avail = sorted(m.name for m in pkgutil.iter_modules(mlx_models.__path__))
    matched = [m for m in avail if m.lower() in expected_types or any(e in m.lower() for e in expected_types)]
    if matched:
        res["model_type_supported"] = True
        res["matched_arch_module"] = f"mlx_lm.models.{matched[0]}"
        res["mlx_server_supported"] = True
    else:
        notes.append(f"mlx_lm.models lacks {expected_types} (checked {len(avail)} architectures)")
    try:
        from mlx_lm.tuner import lora as lora_mod
        res["lora_switch_linear_present"] = hasattr(lora_mod, "LoRASwitchLinear")
    except Exception as exc:
        notes.append(f"mlx_lm.tuner.lora check error: {exc}")
    try:
        import mlx.core as mx
        import mlx.nn as nn
        layer = nn.Linear(8, 8)
        def loss_fn(m, x):
            h = x
            for _ in range(int(cand.get("loop_passes", 3))):
                h = m(h)
            return mx.mean(h * h)
        lg = nn.value_and_grad(layer, loss_fn)
        loss_val, grads = lg(layer, mx.ones((2, 8)))
        mx.eval(loss_val, grads)
        res["loop_shared_weight_grad_ok"] = bool("weight" in grads)
    except Exception as exc:
        notes.append(f"shared-loop autograd probe error: {exc}")
except ModuleNotFoundError:
    notes.append("mlx_lm not installed in selected Python environment")

# Note: Ollama serving a pre-built registry blob (inkling-2-mini:26b-a5b) does not
# automatically guarantee `ollama create` can convert raw HF safetensors for a custom
# looped-MoE model_type; leave false unless explicitly confirmed via SYMBIOSIS_OLLAMA_CREATE_SUPPORTED=1.
import os
if os.environ.get("SYMBIOSIS_OLLAMA_CREATE_SUPPORTED", "") == "1":
    res["ollama_create_arch_supported"] = True
else:
    notes.append("ollama create raw-safetensors import unverified for looped-MoE (mlx_lm.server supported when arch present)")

res["notes"] = "; ".join(notes)
with open(out_p, "w", encoding="utf-8") as out:
    json.dump(res, out, indent=2)
    out.write("\n")
PYEOF
}

probe_ollama_prefix_cache_and_vram() {
  local out_json=$1
  log "probing Ollama MLX 3-turn shared-prefix cache & resident VRAM at $OLLAMA_URL -> $out_json"
  python3 -I - "$MANIFEST" "$CANDIDATE_ID" "$OLLAMA_URL" "$OLLAMA_BIN" "$out_json" <<'PYEOF'
import json, os, subprocess, sys, time, urllib.request

manifest_p, cand_id, base_url, ollama_bin, out_p = sys.argv[1:6]
with open(manifest_p, encoding="utf-8") as f:
    manifest = json.load(f)
cand = next(c for c in manifest["candidates"] if c["candidate_id"] == cand_id)
tag = cand["ollama_tag"]
inc_tag = manifest["incumbent_base"]["ollama_tag"]
mock_dir = os.environ.get("SYMBIOSIS_OLLAMA_MOCK_DIR", "").strip()

def get_json(path):
    if mock_dir:
        name = path.strip("/").replace("/", "_") + ".json"
        with open(os.path.join(mock_dir, name), encoding="utf-8") as fh:
            return json.load(fh)
    with urllib.request.urlopen(f"{base_url}{path}", timeout=10) as r:
        return json.loads(r.read().decode("utf-8"))

ver = "unknown"
try:
    ver = get_json("/api/version").get("version", "unknown")
except Exception:
    try:
        ver = subprocess.check_output([ollama_bin, "--version"], text=True, timeout=5).strip()
    except Exception:
        pass

try:
    tags_payload = get_json("/api/tags")
except Exception as exc:
    with open(out_p, "w", encoding="utf-8") as out:
        json.dump({"ollama_version": ver, "error": f"Ollama unreachable at {base_url}: {exc}"}, out, indent=2)
    sys.exit(0)

present = {m.get("name", "") for m in tags_payload.get("models", [])}
if tag not in present:
    with open(out_p, "w", encoding="utf-8") as out:
        json.dump({"ollama_version": ver, "error": f"Candidate tag {tag!r} not pulled in local Ollama (present: {sorted(present)[:8]})"}, out, indent=2)
    sys.exit(0)

# Build a deterministic ~2,400-token AILANG reference prefix shared across 3 turns.
block = (
    "module probe/prefix_cache\n"
    "export type Expr = Lit(int) | Add(Expr, Expr) | Mul(Expr, Expr) | Neg(Expr)\n"
    "export pure func evalExpr(e: Expr) -> int = match e {\n"
    "  Lit(n) => n,\n"
    "  Add(a, b) => evalExpr(a) + evalExpr(b),\n"
    "  Mul(a, b) => evalExpr(a) * evalExpr(b),\n"
    "  Neg(x) => 0 - evalExpr(x)\n"
    "}\n"
)
shared_prefix = "You are verifying AILANG modules.\n\n" + "\n".join(f"-- Section {i}\n{block}" for i in range(36))

lease = os.environ.get("AILANG_RIG_LEASE", "").strip()
hdrs = {"Content-Type": "application/json"}
if lease and lease != "none":
    hdrs["X-Rig-Lease"] = lease

msgs = [
    {"role": "system", "content": shared_prefix},
    {"role": "user", "content": "Reply with one short line: what does evalExpr(Add(Lit(2), Lit(3))) return?"},
]
turns = []
hit_cap = False
for turn_idx in range(1, 4):
    body = json.dumps({
        "model": tag,
        "messages": msgs,
        "stream": False,
        "options": {"temperature": 0.0, "num_predict": 256, "num_ctx": 32768},
    }).encode("utf-8")
    t0 = time.perf_counter()
    if mock_dir:
        with open(os.path.join(mock_dir, f"api_chat_turn{turn_idx}.json"), encoding="utf-8") as fh:
            d = json.load(fh)
    else:
        req = urllib.request.Request(f"{base_url}/api/chat", data=body, headers=hdrs)
        with urllib.request.urlopen(req, timeout=600) as resp:
            d = json.loads(resp.read().decode("utf-8"))
    wall_ms = (time.perf_counter() - t0) * 1000.0
    pec = int(d.get("prompt_eval_count") or 0)
    ped_ns = int(d.get("prompt_eval_duration") or 0)
    p_ms = (ped_ns / 1e6) if ped_ns > 0 else wall_ms
    ec = int(d.get("eval_count") or 0)
    ed_ns = int(d.get("eval_duration") or 1)
    tps = (ec / (ed_ns / 1e9)) if ed_ns > 0 and ec > 0 else 0.0
    assistant_msg = d.get("message") or {"role": "assistant", "content": ""}
    if d.get("done_reason") == "length" and not (assistant_msg.get("content") or "").strip():
        hit_cap = True
    turns.append({"prompt_tokens": pec, "prompt_ms": round(p_ms, 2), "decode_tps": round(tps, 2)})
    msgs.append({"role": "assistant", "content": assistant_msg.get("content") or "5"})
    msgs.append({"role": "user", "content": f"Turn {turn_idx + 1}: what does evalExpr(Mul(Lit({turn_idx + 1}), Lit(4))) return?"})

measured_gb = 0.0
try:
    ps = get_json("/api/ps")
    for m in ps.get("models", []):
        if m.get("name") == tag:
            measured_gb = round(float(m.get("size_vram") or m.get("size") or 0) / 1e9, 2)
except Exception:
    pass

payload = {
    "ollama_version": ver,
    "candidate_tag": tag,
    "incumbent_tag_present": inc_tag in present,
    "measured_resident_gb": measured_gb,
    "turn1_prompt_eval_count": turns[0]["prompt_tokens"],
    "turn2_prompt_eval_count": turns[1]["prompt_tokens"],
    "turn3_prompt_eval_count": turns[2]["prompt_tokens"],
    "turn1_prompt_eval_ms": turns[0]["prompt_ms"],
    "turn2_prompt_eval_ms": turns[1]["prompt_ms"],
    "turn3_prompt_eval_ms": turns[2]["prompt_ms"],
    "decode_tps": turns[-1]["decode_tps"] or turns[0]["decode_tps"],
    "hit_thinking_cap": hit_cap,
}
with open(out_p, "w", encoding="utf-8") as out:
    json.dump(payload, out, indent=2)
    out.write("\n")
PYEOF
}

collect_combined_trials_json() {
  local cand_eval_dir=$1
  local inc_eval_dir=$2
  local cand_model=$3
  local inc_model=$4
  local out_json=$5
  python3 -I - "$cand_eval_dir" "$inc_eval_dir" "$cand_model" "$inc_model" "$out_json" <<'PYEOF'
import json, os, sys

cand_dir, inc_dir, cand_m, inc_m, out_p = sys.argv[1:6]

def scan(root, default_model):
    rows = []
    for dirpath, _, filenames in os.walk(root):
        for fn in sorted(filenames):
            if not fn.endswith(".json"):
                continue
            p = os.path.join(dirpath, fn)
            try:
                with open(p, encoding="utf-8") as fh:
                    rec = json.load(fh)
            except Exception:
                continue
            if not isinstance(rec, dict):
                continue
            if "compile_ok" not in rec or "id" not in rec:
                continue
            v = rec.get("validity")
            if isinstance(v, dict) and v.get("valid") is False:
                continue
            out_tok = int(rec.get("output_tokens") or 0)
            rows.append({
                "model": rec.get("model") or default_model,
                "id": rec["id"],
                "trial": int(rec.get("trial") or 1),
                "compile_ok": bool(rec.get("compile_ok")),
                "runtime_ok": bool(rec.get("runtime_ok")),
                "stdout_ok": bool(rec.get("stdout_ok")),
                "output_tokens": out_tok,
                "hit_length_cap": out_tok >= 32000,
            })
    return rows

trials = scan(cand_dir, cand_m) + scan(inc_dir, inc_m)
with open(out_p, "w", encoding="utf-8") as out:
    json.dump({"schema": "ailang.symbiosis.clause5_trials/v1", "trials": trials}, out, indent=2)
    out.write("\n")
PYEOF
}

# Enforce durable non-/tmp paths up front
assert_durable_path "OUT_DIR" "$OUT_DIR"
assert_durable_path "INCUMBENT_DIR" "$INCUMBENT_DIR"
assert_durable_path "MOTOKO_REPO" "$MOTOKO_REPO"
if [ -n "$BANK_MD" ]; then assert_durable_path "--bank-md" "$BANK_MD"; fi
if [ -n "$BANK_JSON" ]; then assert_durable_path "--bank-json" "$BANK_JSON"; fi

resolve_ailang_bin
mkdir -p "$OUT_DIR"

read -r CAND_MOTOKO_ID INC_MOTOKO_ID < <(python3 -I - "$MANIFEST" "$CANDIDATE_ID" <<'PYEOF'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    m = json.load(f)
cand = next((c for c in m["candidates"] if c["candidate_id"] == sys.argv[2]), None)
if cand is None:
    raise SystemExit(f"unknown candidate: {sys.argv[2]}")
print(cand["motoko_model_id"], m["incumbent_base"]["motoko_model_id"])
PYEOF
)

MLX_PROBE_JSON="$OUT_DIR/probe_mlx_lora.json"
PREFIX_PROBE_JSON="$OUT_DIR/probe_prefix_cache.json"
REPORT_MD="$OUT_DIR/clause5_entry_report.md"
REPORT_JSON="$OUT_DIR/clause5_entry_report.json"

# Stage 1: MLX LoRA probe (CPU-only inspection, no rig lock needed)
probe_mlx_lora_capability "$MLX_PROBE_JSON"

# Stage 2+: Acquire rig lock for Ollama prefix-cache probe and solo Motoko runs
acquire_gpu_lock_if_needed
probe_ollama_prefix_cache_and_vram "$PREFIX_PROBE_JSON"

MEASURED_GB="$(python3 -I - "$PREFIX_PROBE_JSON" <<'PYEOF'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    d = json.load(f)
gb = float(d.get("measured_resident_gb") or 0.0)
print(f"{gb:.2f}" if gb > 0 else "")
PYEOF
)"

RESIDENT_ARGS=()
if [ -n "$MEASURED_GB" ]; then
  RESIDENT_ARGS=(--measured-resident-gb "$MEASURED_GB")
fi

if [ "$PROBES_ONLY" = "1" ]; then
  log "--probes-only set; synthesizing preflight Clause 5 report without 24-trial Motoko runs"
  "$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_base_watch/main.ail \
    --mode report \
    --manifest "$MANIFEST" \
    --candidate "$CANDIDATE_ID" \
    --prefix-probe-json "$PREFIX_PROBE_JSON" \
    --mlx-probe-json "$MLX_PROBE_JSON" \
    "${RESIDENT_ARGS[@]+"${RESIDENT_ARGS[@]}"}" \
    --out-md "$REPORT_MD" \
    --out-json "$REPORT_JSON"
  [ -n "$BANK_MD" ] && { mkdir -p "$(dirname "$BANK_MD")"; cp "$REPORT_MD" "$BANK_MD"; }
  [ -n "$BANK_JSON" ] && { mkdir -p "$(dirname "$BANK_JSON")"; cp "$REPORT_JSON" "$BANK_JSON"; }
  exit 0
fi

# Check whether the prefix probe failed fatally (e.g. model missing or Ollama down),
# or whether --abort-on-prefix-miss was requested and prefix cache missed.
PREFLIGHT_JSON="$OUT_DIR/preflight_check.json"
"$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_base_watch/main.ail \
  --mode preflight \
  --manifest "$MANIFEST" \
  --candidate "$CANDIDATE_ID" \
  --prefix-probe-json "$PREFIX_PROBE_JSON" \
  --mlx-probe-json "$MLX_PROBE_JSON" \
  "${RESIDENT_ARGS[@]+"${RESIDENT_ARGS[@]}"}" \
  --out-json "$PREFLIGHT_JSON" >/dev/null

STOP_BEFORE_MOTOKO="$(python3 -I - "$PREFLIGHT_JSON" "$PREFIX_PROBE_JSON" "$ABORT_ON_PREFIX_MISS" <<'PYEOF'
import json, sys
pre = json.load(open(sys.argv[1], encoding="utf-8"))
raw = json.load(open(sys.argv[2], encoding="utf-8"))
abort_miss = sys.argv[3] == "1"
if not pre.get("hardware_fit", {}).get("fits", False):
    print("1")
elif raw.get("error"):
    print("1")
elif abort_miss and not pre.get("prefix_cache_probe", {}).get("healthy", False):
    print("1")
else:
    print("0")
PYEOF
)"

if [ "$STOP_BEFORE_MOTOKO" = "1" ]; then
  log "stopping before 24-trial Motoko suite due to preflight block; writing Clause 5 report"
  "$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_base_watch/main.ail \
    --mode report \
    --manifest "$MANIFEST" \
    --candidate "$CANDIDATE_ID" \
    --prefix-probe-json "$PREFIX_PROBE_JSON" \
    --mlx-probe-json "$MLX_PROBE_JSON" \
    "${RESIDENT_ARGS[@]+"${RESIDENT_ARGS[@]}"}" \
    --out-md "$REPORT_MD" \
    --out-json "$REPORT_JSON"
  [ -n "$BANK_MD" ] && { mkdir -p "$(dirname "$BANK_MD")"; cp "$REPORT_MD" "$BANK_MD"; }
  [ -n "$BANK_JSON" ] && { mkdir -p "$(dirname "$BANK_JSON")"; cp "$REPORT_JSON" "$BANK_JSON"; }
  exit 0
fi

# Stage 3A: Solo Incumbent Control Arm (`motoko-local-gemma4-12b`)
INC_ARCHIVED=0
if [ "$RERUN_INCUMBENT" = "0" ] && [ -f "$INCUMBENT_DIR/motoko_sessions/manifest.json" ] && [ -d "$INCUMBENT_DIR/eval" ]; then
  INC_ARCHIVED="$(python3 -I - "$INCUMBENT_DIR/motoko_sessions/manifest.json" <<'PYEOF'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(int(json.load(f).get("total_sessions_in_dir", 0)))
PYEOF
)"
  log "reusing banked incumbent untrained Motoko baseline at $INCUMBENT_DIR ($INC_ARCHIVED archived sessions)"
else
  ARCHIVED_COUNT=0
  run_solo_motoko_core_arm "$INC_MOTOKO_ID" "$INCUMBENT_DIR"
  INC_ARCHIVED="$ARCHIVED_COUNT"
fi

# Stage 3B: Solo Candidate Arm (`motoko-local-inkling-2-mini`)
CAND_DIR="$OUT_DIR/candidate"
ARCHIVED_COUNT=0
run_solo_motoko_core_arm "$CAND_MOTOKO_ID" "$CAND_DIR"
CAND_ARCHIVED="$ARCHIVED_COUNT"

# Stage 4: Paired & anchor_v1-Anchored ELO Synthesis
COMBINED_TRIALS_JSON="$OUT_DIR/combined_trials.json"
PAIRED_JSON="$OUT_DIR/paired.json"
collect_combined_trials_json "$CAND_DIR/eval" "$INCUMBENT_DIR/eval" "$CAND_MOTOKO_ID" "$INC_MOTOKO_ID" "$COMBINED_TRIALS_JSON"
"$AILANG_BIN" eval-paired --wire=false --json "$CAND_DIR/eval" "$INCUMBENT_DIR/eval" > "$PAIRED_JSON"

"$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_base_watch/main.ail \
  --mode report \
  --manifest "$MANIFEST" \
  --candidate "$CANDIDATE_ID" \
  --anchor-json "$ANCHOR_JSON" \
  --trials-json "$COMBINED_TRIALS_JSON" \
  --paired-json "$PAIRED_JSON" \
  --prefix-probe-json "$PREFIX_PROBE_JSON" \
  --mlx-probe-json "$MLX_PROBE_JSON" \
  "${RESIDENT_ARGS[@]+"${RESIDENT_ARGS[@]}"}" \
  --candidate-sessions-count "$CAND_ARCHIVED" \
  --incumbent-sessions-count "$INC_ARCHIVED" \
  --out-md "$REPORT_MD" \
  --out-json "$REPORT_JSON"

if [ -n "$BANK_MD" ]; then
  mkdir -p "$(dirname "$BANK_MD")"
  cp "$REPORT_MD" "$BANK_MD"
  log "banked Markdown report -> $BANK_MD"
fi
if [ -n "$BANK_JSON" ]; then
  mkdir -p "$(dirname "$BANK_JSON")"
  cp "$REPORT_JSON" "$BANK_JSON"
  log "banked JSON report -> $BANK_JSON"
fi

log "Clause 5 base-model entry gate completed: $REPORT_MD"
exit 0
