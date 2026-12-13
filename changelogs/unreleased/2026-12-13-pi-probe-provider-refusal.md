### Fixed — the pi lane probe read an rc-0 provider refusal as a usable lane (2026-12-13)

`_mc_probe_pi` (`tools/launchd/lib/lane-probe.sh`) returned pi's exit code and nothing else, but
pi exits 0 when the provider refuses: stapledon iteration 169 measured an Ollama Cloud lane at its
weekly usage limit (three `auto_retry_start`, `auto_retry_end success=false`, a final assistant
`message_end` with `stopReason:"error"` and `429: … weekly usage limit`) probe as usable, so the
driver kept routing roles to a dead lane. The probe now reads the final assistant `message_end`:
a refusal returns rc 2 (unusable, the same code `_mc_probe`/`_mc_probe_agy` use; every caller falls
through on any non-zero, and 75 stays reserved for the ration gate), appends
`pi probe: rc 0 but the final assistant message is a provider error: <message head>` to the
captured output and logs the same reason. A retry that recovers (final message `stopReason:"stop"`)
stays usable. Error lines that do not parse also count as a refusal (the runner's anti-vacuity
rule), and an rc-0 stream with no assistant message at all keeps the old usable verdict but logs a
WARNING. The reader is shared, not copied: `scripts/mission_pi_run.sh`'s inline jq moved to
`tools/launchd/lib/pi-provider-error.sh` (`mc_pi_provider_errors`, `mc_pi_error_lines`) and both
callers source it. Ticket `probe-false-green:pi-ollama-429-rc0`; arms P1–P11 in
`test_pi_probe_provider_error.sh` plus a role-loop arm in `test_ollama_quota_admission.sh`.
