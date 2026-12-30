# Motoko Mission — iteration log (append-only)

One entry per mission-control iteration, newest LAST (append). Fixed template — keep every
section, write "none" rather than omitting. Same template as
[v1-mission-log.md](v1-mission-log.md); do not diverge it, so cross-mission comparisons parse.

```markdown
## N — YYYY-MM-DD — <headline>
**Picked**: <backlog item + why it was top>
**Reality check**: <what git/code verification of the doc's status found>
**Shipped**: <commits/branches/PRs, evaluator result + score, or "parked: reason">
**Routing evidence**: model=<m> task-class=<design|plan|execute|evaluate|mechanical>
  round1-score=<n> rounds=<n> corrections=<n>
  provider=<p> agent=<a> cost=<$<n>|quota-bucket:weekly-fable|quota-bucket:weekly-opus|unknown>
**Ruled out**: <hypotheses/approaches refuted this iteration — the anti-re-chase ledger>
**Retro lane**: <skill-fix: file+change | process-fix: change | backlog: new doc | none>
**Next**: <what iteration N+1 should pick up>
```

**Mission-specific note on the "Ruled out" ledger.** This mission's history is dense with
hypotheses that felt right and were wrong — "switch to qwen3.6", "it's a model wall", "the docx
loop is one bug". Every motoko conclusion so far has bottomed out in a harness bug. Write the
refutation down with its evidence; the ledger is the point.

**An idle iteration is a valid entry.** If every queue row is parked or waiting (a release, an
upstream review, rig time), exhausting the unblocked queue is a correct outcome. Record it as a real
entry with `**Shipped**: parked: <what each row waits on>` rather than pulling blocked work forward
to look productive. (The fork-era Phase-0 gate this note used to cite was discharged at the
2026-09-30 reset — `D-MOTOKO-RESET-3`.)

---

> **RESET 2026-09-30 — this live log starts empty.** The charter was reset for motoko main
> (`D-MOTOKO-RESET-1`) and every fork-era entry, **0–39**, now lives in full in
> `motoko-mission-log-archive.md`; the one-line index of ALL of them — the thing to grep before
> picking work, so the loop never repeats itself — is `motoko-mission-index.md`. The next entry is
> **40**, appended below this note. Row numbers in the archived entries are the fork-era queue's;
> the live queue starts at row 20.

## 40 — 2026-12-30 — motoko main (ABI 8.0) resolved-config & `context_limit_resolved` integrity (Row 22a + Clause 4)
**Picked**: Queue Row 22a (`context_limit` resolves to 0 in eval workspaces — fix and pin across `models.yml` `motoko_profile:` entries) + Clause 4 explicit profile routing, the highest-priority open code item executable inside confined AILANG World after Row 23's `ailang-eval harness-kpi` instrument had already landed on `dev`.
**Reality check**: Checked open GitHub issues/PRs through `#3164` (`0` in-flight motoko PRs; `#3135` is an `ailang-core-triage` doc for `std/ai.modelInfo`, not duplicated). Verified Row 23's code instrument (`pkg/evalsuite/eval_analysis/harness_kpi.go`, `cmd/ailang-eval` `harness-kpi --preset local-qwen4`) already shipped (`changelogs/v0.32-current.md:1121`), with only the live rig/cloud reading awaiting post-2026-12-29 Qwen4 35B-A3B banked rows outside confined World. Inspecting `pkg/executor/motoko/parser.go` against `testdata/session_motoko_main_success.jsonl` exposed a systemic ABI 8.0 blind spot: upstream motoko main never emits the retired fork's `runtime_config_resolved` event (`parser.go:461`), so `resolved_profile` and `resolved_extensions` were always `""` on motoko main (rendering `eval_harness.AssertResolvedProfile` vacuous), `context_limit_resolved` (`context_limit: 0`, `profile_key_absent`/`catalogue_absent`) was completely unparsed, `run_summary.motoko_commit` and `cumulative.compaction_ai_applied` were dropped, and `pkg/modelreg/validate.go` did not enforce explicit `motoko_profile` on `agent_cli: "motoko"` entries.
**Shipped**: Episode `sched-20261230t023708z-2808b5a4` — (1) pure Z3-verified AILANG guardrail module `tools/motoko/resolved_config_rules.ail` (`5/5` obligations verified via `ailang verify`, `0` caveats) + `tools/motoko/resolved_config_rules_test.go` (`pkg/embed` parity with `eval_harness` + full audit of all 33 active `models.yml` motoko rows against their canonical profile `context_limit` and prompt/compaction envelope); (2) `pkg/executor/motoko/{context_limit,parser,profile_guard}.go` + unit tests parsing ABI 8.0 `context_limit_resolved`, two-`session_start` `config_profile`/`loaded_extensions`, `run_summary.motoko_commit`, and `cumulative.compaction_ai_applied`, and refusing pre-flight any repo profile that loads `compaction_ai` without `agent.context_limit > 0` (plus setting `"context_limit": 262144` in `.motoko/config/default/config.json`); (3) `pkg/evalsuite/eval_harness/{config_assert,metrics,agent_runner,agent_runner_multi}.go` banking `*int` `resolved_context_limit` + `resolved_context_limit_source` and quarantining blind/`*_absent` sessions via `AssertResolvedContextLimit` / `AssertMotokoResolvedConfig`; (4) `pkg/modelreg/validate.go` enforcing explicit `motoko_profile` on `agent_cli: "motoko"` rows; (5) changelog fragment `changelogs/unreleased/2026-12-30-motoko-resolved-config-context-limit.md`.
**Routing evidence**: model=gemini-carbon-medium task-class=execute
  round1-score=n/a rounds=1 corrections=0
  provider=google agent=agy-world cost=unknown
**Ruled out**: (1) Storing `ResolvedContextLimit` as a bare `int` on `RunMetrics` — ruled out per Iteration 27's lesson because `omitempty` on a value `int` erases `0` from JSON and conflates pre-ABI-8.0/non-motoko unmeasured rows (`nil`) with an explicit `context_limit: 0` failure (`*int` preserves both). (2) Treating any non-empty `profile_miss` in `context_limit_source` as a fatal `*_absent` failure — ruled out because a two-stage `catalogue` hit legitimately records `profile_miss: "profile_key_absent"` while succeeding on `arm: "catalogue"` with `context_limit > 0`; `formatContextLimitSource` emits `*_absent` only when `arm` is unresolved (`""` or `"unknown"`).
**Retro lane**: none
**Next**: Run `ailang-eval harness-kpi --preset local-qwen4 --since 2026-12-29T00:00:00Z` + cloud cohort on the host rig bank to record Row 23's first post-Qwen4 reading on the dashboard, then execute Row 24 (`ailang_tools` paired on/off A/B on local Qwen4 35B-A3B under `rig.lock`).

