#!/bin/bash
# Pilot-5 stage 0 (docs/docs/finetuning/pilot-5.md): the single-shot language test.
#
# Standard mode, no tools, no self-repair: task in, one program out, compile + run + compare.
# Arms differ only in the teaching prompt:  none (ft-none) | slim (ft-slim-v1) | full (v0.16.12).
# Same frozen inputs as the pilot-4 arms: pinned compiler, pinned stdlib, benchmark snapshot.
#
#   tools/finetune/pilot5_baseline.sh [LANE] [TRIALS] [BENCHMARKS] [ARMS]
#   LANE default ollama-gemma4-12b (the untrained model); a fine-tune passes its own lane.
#   ARMS: none | slim | full (as before), or any prompt version registered in the eval folder's
#         prompts/versions.json (e.g. ft-compact-v1, ft-mid-v1); that arm writes to <lane>/<version>.
# Resumable (--skip-existing). Results: eval_results/finetune-pilot5/singleshot/<lane>/<arm>.
#
# Round 6 (design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md), all opt-in:
#   BIN=<eval binary>        default $FT/bin/ailang-ft3 (unchanged); round 6 uses ailang-ft4
#   SS_MAX_OUTPUT_TOKENS=N   single-shot output limit. Unset = the lane's own max_output_tokens
#                            (32000), as before. Set, the lane's max_output_tokens is rewritten in
#                            a COPY of the models file ($OUT/models.max<N>.yml, from
#                            $AILANG_MODELS_PATH or internal/modelreg/models.yml; the registry
#                            itself is never edited) and each arm writes to <arm>-max<N>, so rows
#                            under a different limit are never mixed by --skip-existing.
#   INSTALL_PROMPTS=1        ONLY copy the repo's round-6 prompts (ROUND6_PROMPTS) into the frozen
#                            eval folder and register them in its versions.json, idempotently,
#                            then exit: no rig lock, no eval. Run it once, on purpose, before
#                            the first arm that names them.
set -u
REPO=/Users/voightkampff/dev/sunholo-data/ailang
FT=$HOME/models/finetune
BIN=${BIN:-$FT/bin/ailang-ft3}
PINNED=$FT/bin/pinned
EVALROOT=$FT/evalroot
export AILANG_STDLIB_PATH=$FT/std-ft3/std
export AILANG_OLLAMA_HTTP_TIMEOUT_SEC=1800
[ -f "$AILANG_STDLIB_PATH/list.ail" ] || { echo "pinned stdlib missing" >&2; exit 1; }
[ -x "$PINNED/ailang" ] || { echo "pinned ailang missing" >&2; exit 1; }
[ -d "$EVALROOT/benchmarks" ] && [ ! -e "$EVALROOT/std" ] || { echo "bad eval root" >&2; exit 1; }
cd "$REPO" || exit 1
LANE=${1:-ollama-gemma4-12b}
TRIALS=${2:-5}
BENCHES=${3:-$(python3 -I -c "import json;h=json.load(open('tools/finetune/heldout.json'));print(','.join(h['core']+h['stretch']))")}
ARMS=${4:-none slim full}
OUT=$REPO/eval_results/finetune-pilot5/singleshot/$LANE
mkdir -p "$OUT"
LOG=$OUT/run.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
ROUND6_PROMPTS=${ROUND6_PROMPTS:-ft-compact-v1 ft-mid-v1}
registered(){ python3 -I -c "import json,sys;d=json.load(open(sys.argv[1]));sys.exit(0 if sys.argv[2] in d['versions'] else 1)" "$EVALROOT/prompts/versions.json" "$1"; }
pv(){ case $1 in none) echo ft-none;; slim) echo ft-slim-v1;; full) echo v0.16.12;;
  *) if registered "$1"; then echo "$1"; else echo "bad arm $1: not none/slim/full and not registered in $EVALROOT/prompts/versions.json (INSTALL_PROMPTS=1 first?)" >&2; exit 1; fi;; esac; }

# Copy + register repo prompts into the frozen eval folder. Idempotent: an identical file and an
# identical registry entry are left alone; a DIFFERENT file or entry already there is a hard error
# (the folder is frozen; a changed prompt needs a new version name). Never runs unless INSTALL_PROMPTS=1.
install_prompts(){
  python3 -I - "$REPO/prompts" "$EVALROOT/prompts" $ROUND6_PROMPTS <<'EOP'
import hashlib,json,os,shutil,sys
src,dst,names=sys.argv[1],sys.argv[2],sys.argv[3:]
rv=json.load(open(os.path.join(src,"versions.json")))["versions"]
vp=os.path.join(dst,"versions.json"); text=open(vp).read(); reg=json.loads(text)
asc=next((ea for ea in (False,True) if json.dumps(reg,indent=2,ensure_ascii=ea)+"\n"==text),None)
if asc is None: sys.exit(f"{vp} does not round-trip through json.dumps(indent=2); refusing to rewrite it")
changed=False
for n in names:
    e=rv.get(n) or sys.exit(f"{n}: not registered in the repo's prompts/versions.json")
    s,d=os.path.join(src,os.path.basename(e["file"])),os.path.join(dst,os.path.basename(e["file"]))
    h=hashlib.sha256(open(s,"rb").read()).hexdigest()
    if h!=e["hash"]: sys.exit(f"{n}: repo file hash {h} != registered {e['hash']}")
    if os.path.exists(d):
        if hashlib.sha256(open(d,"rb").read()).hexdigest()!=h: sys.exit(f"{n}: {d} exists with different bytes; refusing")
        print(f"{n}: file already present, identical")
    else:
        shutil.copyfile(s,d); print(f"{n}: copied to {d}")
    have=reg["versions"].get(n)
    if have==e: print(f"{n}: already registered"); continue
    if have is not None: sys.exit(f"{n}: registered differently in {vp}; refusing")
    reg["versions"][n]=e; changed=True; print(f"{n}: registered")
if changed:
    tmp=vp+".tmp"; open(tmp,"w").write(json.dumps(reg,indent=2,ensure_ascii=asc)+"\n"); os.replace(tmp,vp)
EOP
}
if [ "${INSTALL_PROMPTS:-}" = 1 ]; then
  install_prompts || { echo "install_prompts failed" >&2; exit 1; }
  exit 0
fi

# Optional single-shot output limit: a copy of the models file with this lane's limit rewritten.
SUFFIX=
if [ -n "${SS_MAX_OUTPUT_TOKENS:-}" ]; then
  case $SS_MAX_OUTPUT_TOKENS in *[!0-9]*) echo "SS_MAX_OUTPUT_TOKENS must be an integer" >&2; exit 1;; esac
  SUFFIX=-max$SS_MAX_OUTPUT_TOKENS
  LIMITED=$OUT/models.max$SS_MAX_OUTPUT_TOKENS.yml
  python3 -I - "${AILANG_MODELS_PATH:-$REPO/internal/modelreg/models.yml}" "$LIMITED" "$LANE" "$SS_MAX_OUTPUT_TOKENS" <<'EOP' || exit 1
import re,sys
src,out,lane,n=sys.argv[1:5]; s=open(src).read()
i=s.index(f"\n  {lane}:\n")+1; j=re.compile(r"^  [A-Za-z0-9#]",re.M).search(s,i+5).start()
blk,k=re.subn(r"^(    max_output_tokens:) *\d+",rf"\g<1> {n}",s[i:j],count=1,flags=re.M)
if k!=1: sys.exit(f"lane {lane}: no max_output_tokens line to rewrite in {src}")
open(out,"w").write(s[:i]+blk+s[j:])
EOP
  export AILANG_MODELS_PATH=$LIMITED
  log "output limit $SS_MAX_OUTPUT_TOKENS for $LANE via $LIMITED"
fi
for arm in $ARMS; do pv "$arm" >/dev/null || exit 1; done   # fail before the rig lock, not after

if [ "${AILANG_RIG_LOCK_HELD:-}" = 1 ]; then
  log "rig lock held by the caller"
else
  source tools/launchd/rig-lock.sh
  rig_lock_request_yield finetune-pilot5 1800 || log "another handoff in force; waiting normally"
  rig_lock_acquire wait finetune-pilot5 || { log "FATAL: rig lock acquire failed"; exit 1; }
  rig_lock_clear_yield finetune-pilot5
  log "rig lock held: $(cat "$RIG_LOCK_DIR/holder"); disk $(df -g "$HOME" | awk 'NR==2{print $4}') GiB free"
  parent=$$
  ( while kill -0 "$parent" 2>/dev/null; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
fi

for arm in $ARMS; do
  v=$(pv "$arm") || exit 1
  d=$arm$SUFFIX
  log "ARM $d ($v) START lane=$LANE trials=$TRIALS bin=$BIN"
  ( cd "$EVALROOT" && env PATH="$PINNED:$PATH" "$BIN" eval-suite --models "$LANE" --benchmarks "$BENCHES" \
      --langs ailang --trials "$TRIALS" --parallel 1 --no-self-repair --skip-existing \
      --prompt-version "$v" --output "$OUT/$d" ) >> "$OUT/$d.log" 2>&1
  python3 -I tools/finetune/singleshot_score.py "$OUT/$d" --want "$v" --name "$d" | tee -a "$LOG"
done
log "single-shot baseline finished: $LANE [$ARMS]${SUFFIX:+ limit ${SS_MAX_OUTPUT_TOKENS}}"
