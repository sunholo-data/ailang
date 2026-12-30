### Fixed — M-GIT-BINARY-RESOLUTION-SWEEP M4: complete absolute-path `gitexec` sweep to zero bare-name sites (2026-12-29)

Completed the final milestone (M4) of [design_docs/planned/v0_35_0/m-git-binary-resolution-sweep.md](design_docs/planned/v0_35_0/m-git-binary-resolution-sweep.md), converting the last three bare-name `exec.Command`/`exec.CommandContext("git", ...)` production call sites to `internal/gitexec` and ratcheting `scripts/git_exec_baseline.txt` to empty (0 remaining sites across `cmd/`, `internal/`, and `pkg/`):

- **`internal/pkg/authority.go`**: `gitCommand` now invokes `gitexec.Command(full...)` so all package-surface git operations resolve `git` to an absolute path through the single auditable resolver while preserving the `AILANG_AGENT_POLICY` confinement gate and hardened git flags.
- **`internal/gitutil/remote.go`**: `GitHubOwnerRepo` now invokes `gitexec.CommandContext(ctx, ...)` instead of bare-name `exec.CommandContext(ctx, "git", ...)`.
- **`pkg/evalsuite/eval_harness/gemini_evaluator_bridge.go`**: `runGit` now invokes `gitexec.Command(args...)` instead of bare-name `exec.Command("git", ...)`.
- **Regression & boundary tests**:
  - `tools/check-git-exec/main_test.go`: added `TestRealTree_ZeroBareGitExecAndSingleLookPath` asserting zero bare-name git exec sites across `cmd/`, `internal/`, and `pkg/`, an empty `scripts/git_exec_baseline.txt`, and the single `exec.LookPath("git")` invariant inside `internal/gitexec`.
  - `internal/pkg/authority_boundary_test.go`: extended `TestPkgAuthorityBoundary` and `TestPkgAuthorityBoundaryDetects` to block direct `gitexec.Command`/`gitexec.CommandContext` calls outside `internal/pkg/authority.go`.
  - `internal/pkg/authority_test.go`: updated `TestGitHardenedEnv` to assert `filepath.IsAbs(cmd.Path)` and `cmd.Args[0] == cmd.Path`.
  - `internal/gitutil/remote_test.go`: added `TestGitHubOwnerRepoCanceledContext`.
