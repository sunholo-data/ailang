# Triage: Staticcheck SA1012 in eval-harness empty-code guard test (nil context.Context)

- **Date**: 2026-12-03
- **Source**: scheduled triage iteration 73 (design-only; CI red since 9574a1f, still red at reviewed head 7d3dd7a9)
- **Class**: bug (lint) — one-line test fix, no semantics change
- **Recommend**: direct-fix (trivial-fix gate: exact change stated below; needs operator authorization before implementation)
- **Searched**: `NewAILANGRunnerWithTask(nil`, `WithTask(nil`, `SA1012`, `context.Background` in `internal/eval_harness/`, `empty code` in design_docs/
- **Estimate**: 1 line in `internal/eval_harness/runner_empty_code_test.go` (plus local `make lint` + targeted test run)
- **Status**: design-only — implementation, sprint dispatch and approval held for operator authorization

## Failure

CI lint job ("Install and run golangci-lint") reports **Staticcheck SA1012** at
`internal/eval_harness/runner_empty_code_test.go:6:31`, first red at 9574a1f
(the commit that added this test) and still red at reviewed head 7d3dd7a9.
Last green CI: edf6d893e2. No fix had landed at triage time — the reviewed head
is the local working tree and line 6 still passes `nil` (nothing to cite).

- First red run: https://github.com/sunholo-data/ailang/actions/runs/47080991988
- Reviewed failure (lint job): https://github.com/sunholo-data/ailang/actions/runs/47114424351/job/144281470824
- Pinned verification by OpenAI GPT-6 Luna; independent concurrence by MiniMax M3.

SA1012 is "do not pass a nil Context, even if the function permits it". The flagged
argument is the first parameter of:

```go
// internal/eval_harness/runner.go:213
func NewAILANGRunnerWithTask(ctx context.Context, ailangPath string, caps []string, taskID string, spec *BenchmarkSpec) *AILANGRunner
```

## Why the test passes at runtime but fails lint

`NewAILANGRunnerWithTask` stores the ctx (`ctx: ctx`, runner.go:221) and
`r.ctx` is read at exactly one site, runner.go:345, guarded by `if r.ctx != nil`
(`telemetry.InjectTraceContext`) — on the subprocess-spawn path. The test's
purpose, the **empty-code guard** (Field Note 31), takes the early return at
runner.go:244–255 (`strings.TrimSpace(code) == ""` → `CompileOk=false,
RuntimeOk=false, ExitCode=1`) *before* the spawn path, so the nil ctx is never
dereferenced and the test is green under `go test`. Staticcheck still correctly
flags the nil literal at the call site. This is a lint-only defect; there is no
runtime bug.

## Recommended fix (exact change)

`internal/eval_harness/runner_empty_code_test.go:6`:

```go
// Before
r := NewAILANGRunnerWithTask(nil, "ailang", nil, "", nil)
// After
r := NewAILANGRunnerWithTask(t.Context(), "ailang", nil, "", nil)
```

`t.Context()` matches the idiom already used by the sibling tests
(`runner_test.go:194,232`) and is available (go.mod: go 1.26.11). Equally
acceptable: `context.Background()`, matching `runner_binary_test.go:10,15` —
either satisfies SA1012; pick one and keep the file's import list consistent
(`t.Context()` adds no import; `context.Background()` would need
`"context"` imported).

## Why this preserves the empty-code guard coverage

The guard under test lives in `Run` and never touches the ctx: the
`strings.TrimSpace(code) == ""` branch returns a synthetic `RunResult` before
any workspace creation or subprocess spawn (runner.go:244–255), so the only
behavioral difference between `nil` and a real context is on the spawn path,
which this test never reaches. The test body needs **zero assertion edits**:
the loop over `{"", "   \n\t  "}` and the three assertions
(`CompileOk == false`, `RuntimeOk == false`, `ExitCode != 0`) stay byte-for-byte
identical. Coverage of the Field Note 31 misclassification guard is fully
preserved.

## Systemic audit — single site, no pattern

Greps for `NewAILANGRunnerWithTask(nil` and `WithTask(nil` across the repo hit
only this line. All other call sites already pass a real context:
`runner_test.go` (`t.Context()`), `runner_binary_test.go`
(`context.Background()`), `agent_validation.go:202` (`context.Background()`),
`langreg_wire.go:38` (caller-supplied). No sweep needed; no second latent
SA1012 site exists. Per CLAUDE.md Principle 3, the audit was run and the
answer is "one-off".

## Verification plan (for the test owner, post-authorization)

1. Local: `make lint` — SA1012 gone (golangci-lint with staticcheck enabled,
   `.golangci.yml`; no exclusions currently cover `_test.go` for staticcheck,
   only for forbidigo — no config change is proposed or needed).
2. Local: `go test ./internal/eval_harness/ -run 'TestAILANGRunner_EmptyCodeFailsCompilation'`
   — still passes, proving the guard coverage survived.
3. Push the one-line branch; the PR's lint job ("Install and run golangci-lint")
   must be green — that is the CI confirmation, since the red runs cited above
   are the same job. Optionally also run the full eval_harness test package to
   confirm no sibling regressions.
4. Restore note: last fully green CI was at edf6d893e2; the fix PR supersedes
   the red sequence 9574a1f → 7d3dd7a9.

Local-environment caveat: this triage container has no Go toolchain or
golangci-lint, so the SA1012 reproduction is taken from the CI lint log and
confirmed by code reading (the nil literal at line 6 col 31 against the
`context.Context` signature at runner.go:213). The owner should still run
`make lint` locally before pushing as step 0 of the verification plan.

## Scope notes

- **No Conflict Surface section**: this touches a test file only, not
  `internal/parser/|lexer/|ast/|types/|elaborate/|iface/|codegen/|eval/|vm/|effects/`
  or `cmd/ailang/exec.go`.
- **No `ailang check` gate applies**: no AILANG language claims are made.
- **No quorum**: optional for docs of this class; a one-line lint fix with a
  single verified mechanism is not worth reviewer spend. Controller verdict:
  pass, premise verified by reading runner.go:213/221/244–255/345.
- **Axioms**: not applicable beyond noting no language semantics, effects, or
  determinism surface is touched (score 0 across; trivial-fix class).

## Routing

Per AGENTS.md this is a **trivial fix** (one line, obvious semantics): the
exact change is stated above; the operator's authorization to implement (or a
sprint dispatch) is the remaining gate. Nothing in this doc should be
implemented from this branch — implementation, sprint dispatch and approval
are held for the operator.
