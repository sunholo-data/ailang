# Fleet iteration 174 — Gates 0–3 readings

Fire `fleet-1796488086-3866`, attempt 1, 2026-12-05. Controller `claude:claude-opus-5-5`.

## Driver
- The idle pre-check woke this fire: "inputs changed since the last no-pick fire (`f33fc4ab…` tickets=13 ledger=52 open=4 directives=0 inbox=53 required=5 red=1)". The 11:27 fire had exited idle at tickets=12, inbox=52, red=0.

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled`: absent (armed). gh `sunholo-voight-kampff`. Billing tripwire CLEAN.
- `scripts/mission_directives.sh --issue 2504`: 0 allowlisted directives in 29 comments. The watermark file is absent, so the whole issue was read.
- `scripts/mission_gate0_self_notices.sh` (#2504, prev #2445): rc 0, with 0 crash notices. The same two transcript-scan notices on #2445 (fires `fleet-1795741616-87106` and `fleet-1795874975-65601`) as iterations 156–173. Control 852:10 ok.
- Routing env:
  - Designer `claude:claude-opus-5-5` (recipe).
  - Planner and executor `codex:gpt-6.2-sol` (recipe).
  - Evaluator `sonnet` (agent-tool).
  - `MISSION_ROUTING_NOTE` empty; `MISSION_OVER_RATION=google`.

## Gate 1
- The pin is origin/dev `d98ba4f4b` (drift 0) at fire start. The Gate 1 base is `d98ba4f4b…`@2026-12-05T16:29:12Z. Origin/dev then moved to `9e5f3c13c` and later `636440ce7`, all attended work.
- Skill drift: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at the resolved symlink target (`~/dev/sunholo-data/ailang`). The pin CWD copy is the same commit.
- Open fleet PRs (`--author @me`, filtered to `fleet/`): none.
- Tickets: 13 ([tickets.json](tickets.json)). One is new: `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77, 15:08Z, 1 slot, blocking none). The other 12 have the same `last_seen` as at iteration 173.
- Ledger: `mission_decisions.sh --check` is valid with 52 rows. OPEN rows: D-FLEET-44, 45, 52, 53.

## Dev CI
Required contexts (branch protection): `test`, `lint`, `build`, `docs-gate`, `checks`.

| Head | Required reds | Non-required reds |
|---|---|---|
| `de575c0b1` | `checks`, and the `test-windows` leg (ticket evidence) | — |
| `d98ba4f4b` | `checks` | `Build windows-latest` |
| `9e5f3c13c` (first head with `438904551`) | `docs-gate` | `test-windows`, `Build windows-latest`, SonarCloud |

At `9e5f3c13c`, `checks` turned green and `docs-gate` turned red. All 22 runs completed.

- **`docs-gate`.** `docs-build` (job 145743218479, 97 KB log) fails with: MDX compilation failed for `docs/docs/guides/package-publishing.md`, "Expected a closing tag for `<dep>` (40:309-40:314)". Line 40 holds `PUB026` ("publish <dep> first"), last touched by `e4bc2d4fd` (attended, M-PKG-PARALLEL-AGENTS S3 M5).
  - The path is inside fleet write scope (`docs/**`). Clearing a required dev red there is the OPEN ruling D-FLEET-52, whose default is B, so the fleet did not touch it.
- **`test-windows`.** Job 145743225814 (72,873 B log; 176 package result lines as the control). Three `--- FAIL` lines:
  - `TestContentHashToleratesConcurrentAtomicWrites`: `walk_test.go:96`, 50 of 1322 hashes failed, "being used by another process".
  - `TestLeaseConcurrentClaimsOneWinner`.
  - `TestLeaseConcurrentTakeoverOneWinner`.
- At `636440ce7`, no later commit touches `docs/docs/guides/package-publishing.md` or `internal/pkg/`, so both reds persist.

## Gate 2
- Changed inputs: the new ticket, plus 13 attended commits on dev.
- The new ticket's fix `438904551` sits outside fleet scope (`cmd/ailang/pkg_docs_module_test.go`, `internal/pkg/walk_test.go`). It is an ancestor of origin/dev.
  - Under D-FLEET-46 = A, the precedent being iterations 169 and 170, the fleet may resolve it once the fix covers the ticket's own repro.
  - It covers 2 of the 3 named failures, so the ticket is not resolvable.
- Other tickets: no `last_seen`, slots or ruling change since 173, so 173's screen stands.
- Controller screen: NONE.
- Independent judge: NONE 85% ([judge](judge.md)). The controller verified the judge's two load-bearing claims (the walk test still fails, and `docs-gate` is red on MDX) first-party, from the job logs.

## Gate 3
- Nothing to route. Designer, planner and executor had no work. The evaluator ran as the judge.
- Handed both reds to `mission-v1` (`inbox_1796489609523_3060531a`). The body was verified with `read --peek --json`.
