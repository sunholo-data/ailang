### Security — Complete M-GIT-BINARY-RESOLUTION-SWEEP (M4: 0 bare git exec sites) (2026-12-28)

Converted the final three bare-name `exec.Command("git", ...)` / `exec.CommandContext(ctx, "git", ...)` call sites across the repository (`internal/gitutil/remote.go`, `internal/pkg/authority.go`, and `pkg/evalsuite/eval_harness/gemini_evaluator_bridge.go`) to route through the shared absolute-path resolver `internal/gitexec`.

- Ratcheted `scripts/git_exec_baseline.txt` from 3 down to 0 (empty); `tools/check-git-exec` now pins 0 bare-name git exec sites across `cmd/`, `internal/`, and `pkg/`, with `internal/gitexec/gitexec.go` as the sole `LookPath("git")` call.
- Extended `internal/pkg/authority_boundary_test.go` to also forbid direct `gitexec.Command` / `gitexec.CommandContext` calls outside `internal/pkg/authority.go` so `AILANG_AGENT_POLICY` confinement cannot be bypassed via `gitexec`.
- Updated `TestGitHardenedEnv` in `internal/pkg/authority_test.go` to assert absolute path resolution via `gitexec`.
- Design doc: `design_docs/planned/v0_35_0/m-git-binary-resolution-sweep.md` (sprint plan M4).
