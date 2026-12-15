### Changed — pi agent evals no longer load the machine's skills, prompt templates or context files (#2154)

Every pi agent eval now passes `--no-skills`, `--no-prompt-templates` and `--no-context-files`. Before this, only the lean lane did.

Ordinary evals had carried a ~3.6k-token skills catalog in their system prompt, and its contents depended on what was installed on that machine. pi's own system prompt and tool set are unchanged; whether trimming the tool set changes agent behaviour needs a separate A/B. Mission stages and coordinator tasks keep discovery.

This implements the 2026-11-09 ruling D-TRIAGE-79 = A, reaffirmed 2026-12-15.

⚠️ **Baseline boundary, 2026-12-15:** pi agent-eval rows banked before this change ran with the skills catalog. Do not pair them with later rows in `eval-paired` or an ELO fit without accounting for the boundary.
