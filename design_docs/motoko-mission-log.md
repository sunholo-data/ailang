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

## 40 — 2026-12-23 — row 23 M1: committed three-harness paired + ELO KPI instrument (`ailang eval-paired --kpi`)
**Picked**: Row 23 (`[NEXT]`, top of `D-MOTOKO-GROOM-1` queue `23 → 22a → 24 → 27 → 20 → 25`), Milestone 1 (the committed, re-runnable `ailang` KPI instrument; live rotation + cloud bank reading is M2, outside the networkless World worktree).
**Reality check**: Audited open PRs (`#2932..#2954`, `#2940`) — zero in-flight Motoko KPI or `eval-paired` PRs. Checked `docs/static/benchmarks/os/latest.json` (still pooled per-model pass rates only), `tools/rig-value-report.sh` (still pools `stdout_ok` without `Validity` or `error_category` defect exclusion), and `internal/ops/cli/eval_paired.go` (previously 2-directory `<on-dir> <off-dir>` only, with no shared-directory harness splitting, no `--since`/`--until` window bounds, no defect-first exclusion ledger, and no `FitFromTrials` ELO fit). Also noted `MOTOKO.md` has advanced to §22 (`8e66888a` on `sunholo/main-dst-20261222`, Docker pin updated 2026-12-22).
**Shipped**: `pkg/evalsuite/eval_analysis/harness_kpi.go`, `pkg/evalsuite/eval_analysis/paired_cli.go`, `pkg/evalsuite/eval_analysis/headline_kpi.go` (`HeadlineKpiMotokoHarness` + `AttachMotokoHarnessKpi`), `internal/ops/cli/eval_paired.go`, plus TDD suites in `harness_kpi_test.go`, `paired_cli_test.go`, `headline_kpi_test.go`, and `eval_paired_kpi_test.go`. Verified via `go test ./pkg/evalsuite/eval_analysis`, `go vet ./pkg/evalsuite/eval_analysis`, `go test ./internal/diag -run 'TestOpsHasZeroInternalImports|TestLanguageCoreIsALeaf|TestLanguageBinaryIsALeaf'`, `go test ./internal/cihygiene`, and `gofmt -l`.
**Routing evidence**: model=gemini-carbon-medium task-class=execute
  round1-score=100 rounds=1 corrections=0
  provider=google agent=agy cost=unknown
**Ruled out**: Adding a new top-level `eval-harness-kpi` command — ruled out because `.surface-golden/cli.json` and `commands_top_level` freeze top-level command routes, and row 23 explicitly names `ailang eval-paired`; extending `ailang eval-paired --kpi` keeps the top-level CLI surface frozen while preserving 2-arm compatibility. Also ruled out post-dedup time filtering: `LoadRows` deduping before `--until` would allow a post-window retry to evict an in-window row.
**Retro lane**: none
**Next**: Row 23 M2 — run `ailang eval-paired --kpi --since 2026-09-30T10:00:00Z` on the live `eval_results/rotation/os-rolling` bank (`motoko-local-qwen3-8-27b-microrag`, `pi-qwen3-8-27b`, `opencode-qwen3-8-27b`) and one cloud model cohort across all three harnesses, and publish the first reading to the dashboard (`headlineKpis.motokoHarnessKpi`); then row 22a (`context_limit_resolved` telemetry + non-zero profile assertion).
