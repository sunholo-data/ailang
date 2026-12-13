# shellcheck shell=bash
# pi-provider-error.sh — the ONE reader for "pi exited 0, but the provider refused".
#
# pi reports a provider refusal (401 bad key, 423 rig lease, 429 usage limit, ...) as an
# assistant message_end with stopReason "error" and an errorMessage, and still exits 0 —
# after auto-retrying, it ends with auto_retry_end success=false and agent_settled.
# Sourced by scripts/mission_pi_run.sh (the role-run verdict) and lib/lane-probe.sh
# (_mc_probe_pi, the lane probe). Before 2026-12-13 only the runner read this; the probe
# returned pi's rc alone, so a quota-exhausted Ollama Cloud lane probed as usable
# (stapledon iteration 169, queue row 90). Two parsers for one concept is how they drift.
#
# The final ASSISTANT message_end is authoritative: auto_retry_end only exists when pi
# retried (a 401 or 423 never retries), and a retry that recovers ends with an assistant
# message_end stopReason "stop" — usable, whatever errors came before it.

PI_PROVIDER_CAPACITY_RE='^\s*(402|429)\b|usage.?limit|quota|rate.?limit|insufficient.?credits|too many requests'

# mc_pi_provider_errors [FILE] — NDJSON on FILE or stdin → one JSON object on stdout, or
# NOTHING when jq is missing or the program fails (callers must treat empty as unparsed):
#   n              assistant message_end events with stopReason "error"
#   last           errorMessage of the last such event (first 300 chars)
#   assistant      assistant message_end events parsed at all
#   final_error    the final assistant message_end has stopReason "error"
#   final_message  its errorMessage (first 300 chars) when final_error, else ""
#   quota          final_error AND final_message matches PI_PROVIDER_CAPACITY_RE
# Per-line fromjson? so a truncated line (killed write) or a stderr line merged into the
# stream cannot zero the count.
mc_pi_provider_errors() {
  grep '"type":"message_end"' "${1:--}" 2>/dev/null | jq -cRn --arg re "$PI_PROVIDER_CAPACITY_RE" '
  [inputs | fromjson? | .message? | select(type == "object" and .role == "assistant")] as $a
  | [$a[] | select(.stopReason == "error")] as $e
  | ($a | last) as $l
  | (($l != null) and ($l.stopReason == "error")) as $fe
  | {n: ($e | length),
     last: ((($e | last) // {}) | .errorMessage // "" | .[0:300]),
     assistant: ($a | length),
     final_error: $fe,
     final_message: (if $fe then ($l.errorMessage // "" | .[0:300]) else "" end),
     quota: ($fe and (($l.errorMessage // "") | test($re; "i")))}' 2>/dev/null
}

# mc_pi_error_lines [FILE] — count of message_end lines that carry stopReason "error" as
# TEXT, no JSON parse. The anti-vacuity instrument: when this is > 0 and
# mc_pi_provider_errors parsed none, the parser is what failed, not the provider.
mc_pi_error_lines() {
  grep '"type":"message_end"' "${1:--}" 2>/dev/null | grep -c '"stopReason":"error"' | tr -d ' '
}
