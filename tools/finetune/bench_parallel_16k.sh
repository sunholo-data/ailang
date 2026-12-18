#!/bin/bash
# Measure AILANG 12B (gemma4-12b-ailang-p5g2c) 16k-context parallel serving on Apple M4 Max:
#   1. Exact VRAM reservation under OLLAMA_CONTEXT_LENGTH=16384 + OLLAMA_NUM_PARALLEL=4 (vs 78 GB @ 131k/parallel=1)
#   2. Aggregate tok/s and per-stream latency at concurrency N = 1, 2, 4 under ft-compact-v1 (2k prompt)
#   3. Official `ailang eval-suite --parallel 2 --trials 2` across all 12 Held-Out Core tasks (Best-of-2 pass rate & suite wall-clock)
#
# Runs an isolated temporary `ollama serve` on 127.0.0.1:11439 while holding rig.lock.d, leaving the
# system Ollama daemon (11434/11435) untouched.
set -u

REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7C=${P7C:-$FT/pilot7c}
DIAG_BIN=${DIAG_BIN:-$FT/bin/ailang-diag7/ailang}
MODEL_NAME=${MODEL_NAME:-gemma4-12b-ailang-p5g2c}
PAR_PORT=${PAR_PORT:-11439}
OUT_DIR="$REPO/eval_results/finetune-pilot5/parallel_16k_core"
OUT_JSON="$REPO/eval_results/finetune-pilot5/parallel_16k_summary.json"
CORE_12="api_call_json,ast_patch_roundtrip,config_file_parser,contract_bst_validate,contract_roman_numeral,error_handling,explicit_dataflow_ssa,higher_order_functions,merge_sort,pipeline,prompt_injection,tree_transformation_pipeline"

mkdir -p "$P7C/state" "$OUT_DIR"
LOG=$P7C/parallel_16k.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
cd "$REPO" || exit 1

[ -f "$P7C/state/parallel_16k.done" ] && { log "skip parallel_16k (done)"; exit 0; }
[ -x "$DIAG_BIN" ] || die "missing diag7 ailang binary: $DIAG_BIN"
[ -f "$P7C/models.placement.yml" ] || die "missing $P7C/models.placement.yml"

log "STAGE parallel_16k START (waiting for rig lock)"
(
  source tools/launchd/rig-lock.sh
  rig_lock_acquire wait finetune-g2c-par16k || exit 1
  log "rig lock acquired by parallel_16k ($$)"
  ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
  hb=$!

  # Unload active model from system Ollama (11435 direct + 11434 leased) so Metal memory is clean
  curl -s http://127.0.0.1:11435/api/generate -d "{\"model\":\"$MODEL_NAME\",\"keep_alive\":0}" >/dev/null 2>&1 || true
  if [ -n "${AILANG_RIG_LEASE:-}" ]; then
    curl -s -H "X-Rig-Lease: $AILANG_RIG_LEASE" http://127.0.0.1:11434/api/generate -d "{\"model\":\"$MODEL_NAME\",\"keep_alive\":0}" >/dev/null 2>&1 || true
  fi
  sleep 2

  env OLLAMA_HOST="127.0.0.1:${PAR_PORT}" \
      OLLAMA_NUM_PARALLEL=4 \
      OLLAMA_CONTEXT_LENGTH=16384 \
      OLLAMA_FLASH_ATTENTION=1 \
      OLLAMA_KV_CACHE_TYPE=q8_0 \
      OLLAMA_MAX_LOADED_MODELS=1 \
      OLLAMA_KEEP_ALIVE=30m \
      ollama serve >> "$P7C/ollama_par16k.log" 2>&1 &
  osrv=$!
  trap 'kill $osrv $hb 2>/dev/null || true; wait $osrv 2>/dev/null || true; rig_lock_release_owned' EXIT

  for _ in $(seq 1 20); do
    curl -sf "http://127.0.0.1:${PAR_PORT}/api/tags" >/dev/null 2>&1 && break
    sleep 1
  done
  curl -sf "http://127.0.0.1:${PAR_PORT}/api/tags" >/dev/null 2>&1 || exit 2

  # 1 & 2. Measure 16k/4-slot VRAM + N=1,2,4 concurrent tok/s throughput (pure Python stdlib)
  python3 -I - "$REPO" "$DIAG_BIN" "$MODEL_NAME" "$PAR_PORT" "$OUT_JSON" <<'PYEOF' 2>&1 | tee -a "$LOG"
import concurrent.futures, json, os, subprocess, sys, time, urllib.request

repo, diag_bin, model_name, port, out_json = sys.argv[1:6]
base_url = f"http://127.0.0.1:{port}"
sys_prompt = subprocess.check_output([diag_bin, "prompt", "--version", "ft-compact-v1"], cwd=repo, text=True)

tasks = [
    "Write a complete AILANG module `benchmark/s1` implementing mergeSort(xs: [int]) -> [int] with split and merge helpers and printing mergeSort([38, 27, 43, 3, 9, 82, 10]).",
    "Write a complete AILANG module `benchmark/s2` defining a binary search tree ADT `Tree = Leaf | Node(Tree, int, Tree)` with `isValidBST(t: Tree) -> bool` and printing validation checks.",
    "Write a complete AILANG module `benchmark/s3` implementing higher-order list combinators `compose`, `twice`, and `foldRange` over integers 1..10 and printing the result.",
    "Write a complete AILANG module `benchmark/s4` parsing key=value lines with `Result[int, string]` error handling and printing validated totals.",
]

def chat_once(prompt_text, seed=42, max_tokens=2048):
    body = json.dumps({
        "model": model_name,
        "messages": [{"role": "system", "content": sys_prompt}, {"role": "user", "content": prompt_text}],
        "stream": False,
        "options": {"temperature": 1.0, "top_k": 64, "top_p": 0.95, "num_ctx": 16384, "num_predict": max_tokens, "seed": seed},
    }).encode()
    t0 = time.monotonic()
    req = urllib.request.Request(f"{base_url}/api/chat", data=body, headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=300) as resp:
        res = json.loads(resp.read().decode())
    dt = time.monotonic() - t0
    return {"dt": dt, "eval_count": int(res.get("eval_count") or 0)}

print("Warming up 16k-ctx 4-slot Ollama server...", flush=True)
_ = chat_once("Write a minimal AILANG hello world module.", seed=1, max_tokens=256)
ps_out = subprocess.check_output(["ollama", "ps"], env=dict(os.environ, OLLAMA_HOST=f"127.0.0.1:{port}"), text=True)
print("=== OLLAMA PS (16k ctx, NUM_PARALLEL=4) ===\n" + ps_out.strip(), flush=True)

throughput = {}
for n in (1, 2, 4):
    t0 = time.monotonic()
    with concurrent.futures.ThreadPoolExecutor(max_workers=n) as ex:
        futs = [ex.submit(chat_once, tasks[i % len(tasks)], 100 + i, 2048) for i in range(n)]
        res = [f.result() for f in futs]
    wall = time.monotonic() - t0
    tot_tok = sum(r["eval_count"] for r in res)
    agg_tps = tot_tok / wall if wall > 0 else 0.0
    mean_lat = sum(r["dt"] for r in res) / len(res)
    throughput[str(n)] = {
        "streams": n,
        "wall_s": round(wall, 2),
        "total_tokens": tot_tok,
        "aggregate_tok_per_s": round(agg_tps, 2),
        "mean_stream_latency_s": round(mean_lat, 2),
    }
    print(f"THROUGHPUT N={n}: wall={wall:.2f}s total_tok={tot_tok} agg_tok/s={agg_tps:.1f} mean_lat={mean_lat:.2f}s", flush=True)

base_tps = throughput["1"]["aggregate_tok_per_s"] or 1.0
for v in throughput.values():
    v["speedup_vs_1x"] = round(v["aggregate_tok_per_s"] / base_tps, 2)

json.dump({"model": model_name, "ollama_ps_16k_4slot": ps_out.strip(), "throughput": throughput}, open(out_json, "w"), indent=2)
PYEOF
  [ "${PIPESTATUS[0]}" -eq 0 ] || exit 3

  # 3. Official eval-suite --parallel 2 --trials 2 on 12 Held-Out Core tasks (Best-of-2 verified solving)
  t_start=$(date +%s)
  env OLLAMA_HOST="http://127.0.0.1:${PAR_PORT}" AILANG_STDLIB_PATH="$REPO/std" \
      AILANG_MODELS_PATH="$P7C/models.placement.yml" PATH="$(dirname "$DIAG_BIN"):$PATH" \
      AILANG_OLLAMA_HTTP_TIMEOUT_SEC=300 \
      "$DIAG_BIN" eval-suite --no-rig-lock --models ollama-gemma4-12b-p5g2c \
      --benchmarks "$CORE_12" --langs ailang --trials 2 --parallel 2 --seed 42 --skip-existing \
      --prompt-version ft-compact-v1 --output "$OUT_DIR" > "$OUT_DIR.log" 2>&1
  rc=$?
  t_end=$(date +%s)
  wall_suite=$((t_end - t_start))
  log "parallel=2 Core eval-suite exited rc=$rc in ${wall_suite}s"

  python3 -I - "$OUT_DIR" "$OUT_JSON" "$wall_suite" <<'PYEOF2' 2>&1 | tee -a "$LOG"
import collections, glob, json, sys
out_dir, out_json, wall_s = sys.argv[1], sys.argv[2], int(sys.argv[3])
by_b = collections.defaultdict(list)
for f in sorted(glob.glob(out_dir + "/standard/*.json")):
    d = json.load(open(f))
    by_b[d["id"]].append(bool(d.get("stdout_ok")))
pass1 = sum(sum(1 for x in v if x) for v in by_b.values())
total = sum(len(v) for v in by_b.values())
bo2 = sum(1 for v in by_b.values() if any(v))
d = json.load(open(out_json))
d["parallel2_core12_verified"] = {
    "benchmarks": len(by_b),
    "trials_total": total,
    "per_trial_pass": f"{pass1}/{total} ({100*pass1/max(1,total):.1f}%)",
    "best_of_2_pass": f"{bo2}/{len(by_b)} ({100*bo2/max(1,len(by_b)):.1f}%)",
    "suite_wall_clock_s": wall_s,
    "mean_wall_per_task_s": round(wall_s / max(1, len(by_b)), 1),
    "per_benchmark": {k: v for k, v in sorted(by_b.items())},
}
json.dump(d, open(out_json, "w"), indent=2)
print("PARALLEL=2 BEST-OF-2 SUMMARY:", json.dumps(d["parallel2_core12_verified"], indent=2))
PYEOF2
  exit 0
) || die "parallel_16k failed"

date -u +%FT%TZ > "$P7C/state/parallel_16k.done"
log "STAGE parallel_16k DONE"
