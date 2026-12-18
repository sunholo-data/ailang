# Fleet iteration 174 — independent judge

Evaluator: Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only. 59,218 tok, 6 tool calls, about 20 min (most of it a bounded wait for CI). The brief carried the question ("what is this fire's pick?") and the changed inputs. It did not carry a controller draft: the controller had none yet, because CI on the fix head was still running.

## Verdict: NONE 85%

The new ticket `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` has a fix on origin/dev (`438904551`), but the fix does not cover the ticket's own repro. At dev `9e5f3c13c`, the first head that contains it, the required `docs-gate` and the non-required `test-windows` are both red.

**Strongest objection (the judge's own):** D-FLEET-17's "if already fixed, resolve as moot" could close the ticket if the Windows failures were only the old ones. The judge rejected that, because the walk test is one of the three failures the ticket names and it still fails. `checks` and `TestPkgDocsModuleFromCache` do look fixed.

## Evidence (CI at `9e5f3c13c40fbbe28817f196b213ae1ff271fe39`)

| Claim | Result |
|---|---|
| Required contexts | `build`, `test`, `lint` and `checks` are success. `docs-gate` is failure, via `docs-build`. |
| Fix on origin/dev | `438904551` touches only `cmd/ailang/pkg_docs_module_test.go` and `internal/pkg/walk_test.go`. Both are outside fleet scope. |
| Home-isolation flags | Fixed: `checks` is success. |
| `TestPkgDocsModuleFromCache` (Windows) | No `--- FAIL` for it in the `test-windows` log (job 145743225814, 72,532 B). This is inferred from absence: `go test` without `-v` prints no `--- PASS` lines. |
| `TestContentHashToleratesConcurrentAtomicWrites` (Windows) | Still fails at `walk_test.go:96`: "50 of 1322 hashes failed … being used by another process". |
| New Windows failures | `TestLeaseConcurrentClaimsOneWinner` and `TestLeaseConcurrentTakeoverOneWinner`, from `669c489f0` (package leases). They are not part of this ticket. |
| Ticket state | 13 open. The new ticket has `slots_lost` 1 and `blocking: none`. The other 12 have the same `last_seen` as at iteration 173. |

## Judge claim corrected by the controller

The judge said D-FLEET-46 "names a fixed set of 11-16 merges". That is too narrow. Iterations 169 and 170 resolved `ci:agy-pin-test-home-isolation` and `ci:modelreg-qwen-slug-pricing-mismatch` under D-FLEET-46 = A, so the class covers later triage CI tickets with attended fixes. The verdict does not change, because the fix does not cover the repro.

## Next

Re-measure once the walk test and the lease tests pass on Windows. Resolve the ticket under D-FLEET-46 = A only when `test-windows` passes the named tests, citing the commit that completes the fix.
