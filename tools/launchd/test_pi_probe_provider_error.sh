#!/bin/bash
# _mc_probe_pi must read pi's NDJSON, not only its rc: pi exits 0 on a provider refusal.
# Measured by stapledon iteration 169 (queue row 90, probe-false-green:pi-ollama-429-rc0):
# Ollama Cloud "429 ... weekly usage limit", 3 auto_retry_start, auto_retry_end success=false,
# final message_end stopReason "error", pi rc 0 — and the driver probed the lane usable.
#
# Runs the REAL lane-probe.sh (_mc_probe_pi + _mc_bounded + lib/pi-provider-error.sh) against
# a stub `pi` that `cat`s a REAL capture from testdata/pi-ndjson/ (provenance:
# test_mission_pi_run_provider_quota.sh header) and exits PI_TEST_RC. Derived inputs are made
# by jq/awk from those captures at test time, exactly as the runner's suite does.
set -u
HERE=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$HERE/lib/test-tmp.sh" || exit 1
FX="$HERE/testdata/pi-ndjson"
TMP=$(mc_test_mktemp_d pi-probe-provider-error) || exit 1
trap 'rm -rf "$TMP"' EXIT

LOG="$TMP/log"
log() { printf '%s\n' "$*" >> "$LOG"; }
# shellcheck source=tools/launchd/lib/lane-probe.sh
. "$HERE/lib/lane-probe.sh" || { echo "FAIL: cannot source lane-probe.sh"; exit 1; }
# Ration gate open and offline: this suite is about the inference verdict only.
MC_OVER_RATION_READ=1; MC_OVER_RATION=""
PROBE_TIMEOUT=20

mkdir -p "$TMP/bin"
cat > "$TMP/bin/pi" <<'STUB'
#!/bin/bash
[ -n "${PI_TEST_STDERR:-}" ] && printf '%s\n' "$PI_TEST_STDERR" >&2
cat "$PI_TEST_FIXTURE"
[ -n "${PI_TEST_SLEEP:-}" ] && sleep "$PI_TEST_SLEEP"
exit "${PI_TEST_RC:-0}"
STUB
chmod +x "$TMP/bin/pi"
PATH="$TMP/bin:$PATH"; export PATH

passed=0; failed=0
check() { if eval "$2"; then echo "PASS: $1"; passed=$((passed+1)); else echo "FAIL: $1"; failed=$((failed+1)); fi; }
probe() { # fixture [rc] [stderr-line] → RC, OUT, LOGTXT
  PI_TEST_FIXTURE="$1" PI_TEST_RC="${2:-0}" PI_TEST_STDERR="${3:-}"
  export PI_TEST_FIXTURE PI_TEST_RC PI_TEST_STDERR
  : > "$LOG"
  _mc_probe_pi ollama/test-model:cloud; RC=$?
  OUT="$MC_BOUNDED_OUT"; LOGTXT=$(cat "$LOG")
}

Q="$FX/quota-429-ollama-session-limit.ndjson"
S="$FX/success-openrouter-probe.ndjson"
E401="$FX/error-401-openrouter-bogus-key.ndjson"
# Precondition: a missing or empty fixture must be a loud FAIL, not a quiet pass of every arm.
for f in "$Q" "$S" "$E401" "$FX/error-423-ollama-rig-lease.ndjson" "$FX/quota-then-success-spliced.ndjson"; do
  check "fixture $(basename "$f") has an assistant message_end" "grep -q '\"type\":\"message_end\"' '$f'"
done
check "quota fixture is the stapledon shape (3 retries, auto_retry_end success=false)" \
  "[ \"\$(grep -c '\"type\":\"auto_retry_start\"' '$Q')\" = 3 ] && grep -q '\"type\":\"auto_retry_end\",\"success\":false' '$Q'"

# Derived from the real captures (same recipes as test_mission_pi_run_provider_quota.sh).
TICKET_MSG='429: {"message":"you (marked) have reached your weekly usage limit, upgrade for higher limits: https://ollama.com/upgrade or add usage credits: https://ollama.com/settings (ref: …)","type":"api_error","param":null,"code":null}'
jq -c --arg m "$TICKET_MSG" 'if .type=="message_end" and .message.role=="assistant" and .message.stopReason=="error" then .message.errorMessage=$m else . end' "$E401" > "$TMP/in-ticket.ndjson"
last_me=$(grep -n '"type":"message_end"' "$Q" | tail -1 | cut -d: -f1)
awk -v n="$last_me" 'NR==n { print substr($0, 1, 400); next } { print }' "$Q" > "$TMP/in-trunc-last.ndjson"
awk '/"type":"message_end"/ && /"stopReason":"error"/ && !done { i = index($0, "\"stopReason\":\"error\""); print substr($0, 1, i + length("\"stopReason\":\"error\"") - 1); done=1; next } { print }' "$E401" > "$TMP/in-unparsed.ndjson"
: > "$TMP/empty.ndjson"
# Verbatim first line of a real rig capture (~/.ailang/state/iter187-kimi-probe.ndjson): pi's
# stderr warning, which _mc_bounded merges into the same stream as the NDJSON.
PI_WARN='Warning: Model "kimi-k3:cloud" not found for provider "ollama". Using custom model id.'

# P1 the ticket's failure: rc 0, 3 retries, final 429 usage limit → unusable, not 75
probe "$Q"
check "P1 quota 429 behind rc 0 is unusable rc 2" "[ $RC -eq 2 ]"
check "P1 evidence names the provider message" "printf '%s' \"\$OUT\" | tail -1 | grep -q '^pi probe: rc 0 but the final assistant message is a provider error: 429: .*usage limit'"
check "P1 log line names the model and the 429" "printf '%s' \"\$LOGTXT\" | grep -q '^pi:ollama/test-model:cloud probe: pi exited 0 but the provider refused — lane unusable (rc=2): 429:'"
check "P1 raw capture is kept in MC_BOUNDED_OUT" "printf '%s' \"\$OUT\" | grep -q '\"type\":\"auto_retry_end\"'"
# P2 the ticket's own weekly-limit text
probe "$TMP/in-ticket.ndjson"
check "P2 weekly usage limit is unusable rc 2" "[ $RC -eq 2 ] && printf '%s' \"\$LOGTXT\" | grep -q 'weekly usage limit'"
# P3/P4 non-capacity refusals are just as unanswered
probe "$E401"
check "P3 401 behind rc 0 is unusable rc 2" "[ $RC -eq 2 ] && printf '%s' \"\$LOGTXT\" | grep -q 'rc=2): 401:'"
probe "$FX/error-423-ollama-rig-lease.ndjson"
check "P4 423 rig lease behind rc 0 is unusable rc 2" "[ $RC -eq 2 ] && printf '%s' \"\$LOGTXT\" | grep -q 'rc=2): 423:'"
# P5 a retry that recovers is usable: the FINAL assistant message decides
probe "$FX/quota-then-success-spliced.ndjson"
check "P5 quota-then-success is usable rc 0" "[ $RC -eq 0 ]"
check "P5 MC_BOUNDED_OUT untouched and nothing logged" "[ \"\$OUT\" = \"\$(cat '$FX/quota-then-success-spliced.ndjson')\" ] && [ -z \"\$LOGTXT\" ]"
# P6 a plain success
probe "$S"
check "P6 success is usable rc 0, silent" "[ $RC -eq 0 ] && [ -z \"\$LOGTXT\" ]"
# P7 anti-vacuity: an error line that greps but does not parse is not an answer
probe "$TMP/in-unparsed.ndjson"
check "P7 unparsed error line is unusable rc 2" "[ $RC -eq 2 ] && printf '%s' \"\$LOGTXT\" | grep -q '(unparsed provider error: 1 message_end line(s)'"
# P8 killed write: last line truncated, earlier errors still parse
probe "$TMP/in-trunc-last.ndjson"
check "P8 truncated last line still unusable rc 2" "[ $RC -eq 2 ]"
# P9 pi's stderr warning merged into the stream must not hide either verdict
probe "$S" 0 "$PI_WARN"
check "P9a success + stderr warning is usable rc 0" "[ $RC -eq 0 ] && [ -z \"\$LOGTXT\" ]"
probe "$Q" 0 "$PI_WARN"
check "P9b quota + stderr warning is unusable rc 2" "[ $RC -eq 2 ]"
# P10 rc 0 with no assistant message at all: pre-fix verdict kept, but never silently
probe "$TMP/empty.ndjson"
check "P10 empty rc-0 output stays usable rc 0" "[ $RC -eq 0 ]"
check "P10 ...and logs a WARNING" "printf '%s' \"\$LOGTXT\" | grep -q 'probe WARNING: rc 0 but no assistant message_end parsed'"
# P11 pi's own non-zero rc passes through unchanged (existing contract)
probe "$S" 1
check "P11 pi rc 1 passes through as rc 1" "[ $RC -eq 1 ]"
# P11b the 124 timeout contract now rides on the early return (judge i198): a non-zero rc is
# returned as-is even when the output is a refusal, and a real _mc_bounded expiry stays 124 —
# the role loop's TIMEOUT notice (mission-control.sh) reads exactly 124.
probe "$Q" 124
check "P11b pi rc 124 with a refusal in its output passes through as 124, not 2" "[ $RC -eq 124 ]"
PI_TEST_SLEEP=5; export PI_TEST_SLEEP; PROBE_TIMEOUT=1
probe "$S"
check "P11b a real probe-timeout expiry returns 124" "[ $RC -eq 124 ]"
unset PI_TEST_SLEEP; PROBE_TIMEOUT=20

echo "passed=$passed failed=$failed"
[ "$failed" -eq 0 ]
