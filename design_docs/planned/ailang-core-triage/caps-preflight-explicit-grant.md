# E_CAPS_MISSING pre-flight refuses explicit narrow --caps grants (multi-mode entries)

- **Date**: 2026-11-30
- **Class**: bug
- **Recommend**: design-doc
- **Status (2026-11-30)**: ruled (a) and IMPLEMENTED — [m-v1-caps-explicit-grant-authoritative.md](../../implemented/v1_0_0/m-v1-caps-explicit-grant-authoritative.md).
- **Searched**: `E_CAPS_MISSING`, `caps_preflight`, `CheckMissingEntryCaps`, `pre-flight`, `caps` across `design_docs/`; no existing doc rules on the explicit-grant case (the rc1 swarm doc pre-ruled `D1=a` but its risks table only anticipates Debug-ghost and pure-entrypoint false positives). Searched `design_docs/planned/` for prior coverage: none found.

Mechanism confirmed: `CheckMissingEntryCaps` (`internal/runner/caps_preflight.go:66`) compares the entrypoint's declared effect row (via `ResolveAutoCaps`) against the granted caps with no distinction between an explicit `--caps` list and `--caps auto` — so a caller who deliberately grants a least-privilege subset is refused at startup instead of failing at first ungranted use, which the runtime already handles. The report is a well-argued bug with a repro (ailang-parse, `docparse/main` declaring `{AI, Clock, Env, FS, IO, Net, Process}`), a downstream casualty (sunholo/ailang_parse 0.61.0 pinned to v0.64.1, sunholo-data/ailang-parse#186), and a proposed fix that is reasonable — but re-opening it is a design decision, not a direct fix:

1. It re-opens the v1.0 CLI authority contract (`D1`), which was a human decision pre-ruled at `D1=a` in `design_docs/implemented/v1_0_0/m-v1-rc1-readiness-and-dx-swarm.md` (decision table, line 138; risks table line 382). The doc's stated rationale for pre-flight is A4's "fail before partial side effects" — the report argues that rationale doesn't apply when a human chose the grant, which is a fair reading but a change to the shipped v1.0 gate contract.
2. There is more than one acceptable remedy, and the report itself names three: (a) explicit `--caps` is authoritative, pre-flight only for `--caps auto` and `[bin]` shims, with an optional stderr note; (b) keep the rule and add an opt-in `--caps-strict`; (c) downstream splits `main` into per-effect-set entrypoints. Which of these is the intended v1.0 contract — and whether the stderr note is wanted — needs a written decision, not an inline code change.
3. The downstream (ailang-parse) is explicitly on hold pending this answer, so an unambiguous contract doc is the deliverable that unblocks them either way.

Recommend a short design doc that settles the v1.0/v1.1 contract for explicit `--caps` vs `--caps auto` vs `[bin]` shims, covering: whether explicit grants bypass pre-flight, whether a stderr note is emitted naming declared-but-ungranted effects, whether `--caps-strict` is added as opt-in, and the CI/test impact (ailang-parse CI currently red on `main`). Implementation itself is small (~10–20 lines in `caps_preflight.go` + `run.go` + docs), but the decision is the work.
