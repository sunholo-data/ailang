# Fleet iteration 169 — independent judge

Sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only. 50,435 tok, 4 tool calls, 191 s.
Question: resolve `ci:agy-pin-test-home-isolation` now, citing `cb6bb75be`, under D-FLEET-46 = A?

**VERDICT: RESOLVE, 90%.**

1. `cb6bb75be` is an ancestor of origin/dev (`b4b924f81`). In `pin_test.go` it changes line 36 from `t.Setenv("HOME", home)` to `testutil.SetHomeDir(t, home)`, adds the import, and adds `//go:build !windows` to four agy test files. The commit also bundles other release-gate fixes.
2. `make check-home-isolation`: `2596 _test.go files; fixture matches: 3; live exemptions: 1`, OK, rc=0.
3. Scratch-copy mutation: control OK rc=0; reverted line → rc=1, `hand-rolled HOME override … internal/executor/agy/pin_test.go:39`.
4. `go test ./internal/executor/agy/ -run 'TestDefaultAgyPath_PrefersPinnedInstall|TestExecute_RefusesUnpinnedBinary' -count=1` → ok. `GOOS=windows go vet` on the package is silent.
5. Dev CI: `gh run list -w CI -b dev --created ">=2026-11-25T07:15Z"` returned 100 runs (11-30 15:25Z .. 12-03 21:23Z). The `checks` logs of the newest 40 were read: 0 `hand-rolled HOME` hits; `home isolation gate: OK` present in all 40 (positive control); 11 of the 40 jobs failed, all after the gate. Not read: 11-25..11-30 (the controller covered those failed jobs).
6. Against: the gate scans every `*.go` file regardless of build tags; it found no other hand-rolled site; the one live exemption is `internal/stdlibroot/userdir_test.go`.

**Strongest objection:** the `!windows` tag in the same commit means the agy tests no longer run on Windows; the original Windows failure was suppressed as well as fixed. The ticket's repro is the isolation-guard finding, which holds; Windows coverage of agy is a separate matter.

**Residuals for the resolution text:** cite the mutation result; note the deliberate Windows gap; note the sampled window; note the guard's documented uncovered classes (HOME held in a variable, `os/exec` Env slices).
