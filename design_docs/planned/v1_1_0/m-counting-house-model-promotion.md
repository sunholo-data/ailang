# M-COUNTING-HOUSE-MODEL-PROMOTION: per-intent model promotion, and the shadow v2 it needs

**Status**: Planned, **not ready for sprint**. Split out of [m-counting-house-discipline](m-counting-house-discipline.md) by Mark's ruling D8 (2026-11-30, option A), after quorum round 2 found its live-evidence path unowned.
**Target**: after the parent's W2 and W4 land.
**Priority**: P1
**Estimated**: not yet; shadow v2 is unestimated. The old W5 estimate (3d) covered promotion only.
**Gates (all must hold before sprint planning):**
- M-AILANG-LANE-EXECUTOR-SHADOW finishes M7 (weekly report + dev enable).
- The parent's W2 (intent rows, ladder, promotion proposal) and W4 (`harm_class`) are on `dev`.
- This doc gets the shadow v2 section written in full, its own Verification Log, and its own `ailang design-quorum` run.

The text below is the W5 section as it stood in the parent at quorum round 2, plus shadow v2 moved into scope. It is the starting point, not a finished design.

## Success Metrics (carried over, re-baselined at sprint planning)

- Within 4 weeks of this doc's sprint start: at least one evidence-backed promotion proposal filed for a cheaper model.
- Within 8 weeks: at least one intent served by a cheaper model than its current pin, promoted on an approved proposal. At the measured volume (parent V19) a tier step needs ≥ 2 weeks of live evidence per intent, so the 4-week target is a proposal, not a promotion.
- Dev-plane smoke (was TST-CHD-08): a candidate model at `shadow` on one intent with N passing shadows → one promotion proposal filed with the evidence; the row moves to `propose` only after Mark approves.

## Solution Design: per-intent model promotion as the cost lever

- The intent row's model chain is ordered **cheapest first**: deterministic → local → flat-rate subscription → metered frontier, matching m-pkg-cascade-deterministic-first.
- **ELO for routing, not Yegge's human-baseline evals** (Mark, 2026-11-30). Yegge scores models against a human gold set. We have no human labels (parent D7) and nowhere near his volume per intent: he assumes 200–1000 graded cases per intent. Measured 2026-11-30 (parent V19): in the last 7 days, `dev` took 318 commits and 53 merged PRs, but the prod coordinator dispatched only 40 tasks (172 over 28 days, about 43 a week, across about 8 intents), and only about 10 a week are shadow-eligible (`ailang_only` agents). Most commits come from attended sessions and the local mission loops, which the coordinator never sees. A pairwise rating fit (`eval-elo`) uses sparse, unbalanced data better: not every model runs every task, difficulty is fitted separately from model strength, and an anchored scale survives baseline shifts that move raw pass rates. **The incumbent model is the anchor, and it plays the role of Yegge's human baseline:** a candidate is placed alone against it (anchored placement, never re-rating the comparators).
- **Two questions, two instruments:**
  - *Which model next?* **ELO**, per (intent, model): it orders the chain and picks the next candidate to shadow. This is [m-mission-elo-routing](../m-mission-elo-routing.md) D6, the per-stratum down-tier probe, with **stratum = intent**.
  - *Good enough to move up a tier?* **Absolute bar plus harm gate** (W2's rule and W4's classes), because ELO answers neither. It is relative (the best of three weak models is still weak), and it counts wins, not what the losses cost (a model that wins 9 of 10 and turns `dev` red on the tenth rates well). The promotion proposal Mark approves carries all three: the ELO placement, the outcome pass rate, and the harm record.
- **Backtesting on banked history.** Live volume per intent is low (28 days, parent V19: design-doc-creator ≈ 10/week, sprint-planner ≈ 8, ailang-core-triage ≈ 6, pkg-sunholo-ailang-parse ≈ 5). For **classification intents** (triage, `ClassifyFailure`, Daneel's labels), whose inputs are banked and whose eventual outcomes are observable later, a candidate is first run **offline on the banked history**. These runs count as shadow evidence and are marked `backtest` on the record, so a proposal shows how much of its evidence is live. For **artifact intents** (design, plan, execute) there is no backtest: the inputs are repo states that cannot be replayed cheaply, so they wait on live shadows.
- **Shadow v2 is in scope here (D8 of the parent).** Executor shadow v1 is `ailang_only` agents only (`internal/coordinator/shadow_config.go:73`: "only ailang_only agents can be shadowed in v1"), about 10 tasks a week. Shadow v2 admits a **model-override** shadow on any agent: same harness, same tool policy, other model, so it measures the model and not the harness. It inherits v1's push refusal (`coordinator_cloud_shadow.go`) and, after the parent's W1 Phase 3, the read-only child credential. Its design is the first section of this doc to be written in full, before any promotion code.
- **Mission-loop stages are intents too.** The local mission loops (design → plan → execute → evaluate) produce most of the fleet's commits and never pass through the coordinator. Their work items already carry `reason_code` (m-mission-runtime-contract), so each stage becomes an intent row (`mission.<name>.<stage>`) and banks into the same evidence. Without this, per-intent ELO runs on about 43 tasks a week spread over about 8 intents.
- Evidence sources: executor shadow (M-AILANG-LANE-EXECUTOR-SHADOW: `ShadowOf` with a `model:` override, which D3 of that doc already allows); `eval-elo` per (intent, model); W4's harm-weighted cost.

  A candidate model enters an intent at `shadow` and climbs the W2 ladder under its own row. **It never inherits the incumbent's tier.**
- **First intents**, chosen for high volume, low variety and an H0/H1-only harm profile:
  1. `pkg.bump.A`
  2. `feedback.triage`
  3. `issue.triage`
  4. the `ai-decide` system-one sites
  5. `daneel.classify`, through Daneel's own adoption

  `sprint.exec` and `design.doc` stay hand-pinned until W4 data exists. They are Wheelhouse work.
- The hand pin stays, as an explicit `pin:` with a required `reason:`. A pin with no reason is a lint failure.

### Example: a cheaper model earns `feedback.triage`

- `feedback.triage` runs on the incumbent pin at `act`. A local model is added to the row at `shadow`.
- It is backtested on the last 60 banked triages whose issues have since closed, then shadows live triages (≈ 6 a week, parent V19) for two weeks: about 12 live. Its classifications are scored against the **eventual outcome**: the issue was later closed as a duplicate, fixed, or won't-fix. No human scores them (parent D7). The proposal shows 60 backtest + 12 live.
- Its recall on `security` is 1.0 and its precision on `bug` is within 2 points of the incumbent, and it causes no H2/H3. So the policy files a promotion proposal with that evidence. Mark approves it, and the row moves to `propose`: its triage writes become approval cards.
- Ten cards later the rule files a second proposal, for `act`. Mark approves it, and the incumbent drops to second in the chain.
- If a later week records one H2, for example a triage that auto-closed a real bug that was then reopened, the row demotes it to `propose`.

## Related Documents

- [m-counting-house-discipline](m-counting-house-discipline.md): the parent; intent rows, ladder, D1 (Mark promotes), D4 harm weights, D7 (no human gold set).
- [m-mission-elo-routing](../m-mission-elo-routing.md): D6 per-stratum down-tier probes; here stratum = intent.
- [v0_55_0/m-ailang-lane-executor-shadow](../v0_55_0/m-ailang-lane-executor-shadow.md): shadow v1; D3 already allows a `model:` override.
- [m-ai-decide-system-one-audit](../m-ai-decide-system-one-audit.md): candidate decision sites.

---

**Document created**: 2026-11-30
**Last updated**: 2026-11-30
