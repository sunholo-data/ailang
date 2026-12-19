# M-WINDOWS-EXEC-BIT-ASSERTION: Root-Cause Fix for the dev `test-windows` Red

**Status**: Planned
**Target**: v1.1.0
**Priority**: P0 (High) — blocks the release gate, not just dev signal
**Estimated**: 0.5–1 day (2h implementation + anti-vacuity self-test, remainder CI round-trips)
**Dependencies**: None

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

This change touches only a Go test file (`internal/cihygiene`); no language semantics,
effects, or runtime behavior change.

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Makes the `test-windows` job's verdict deterministic (it is currently deterministically RED on every Windows run since d3cf6637d, for a reason unrelated to the code under test). The assertion moves from a host-filesystem artifact (platform-dependent) to the committed git tree mode (platform-independent). |
| A2: Replayability | 0 | No trace/replay surface changes. |
| A3: Effect Legibility | 0 | No effect annotations touched. |
| A4: Explicit Authority | 0 | No capability changes. |
| A5: Bounded Verification | +1 | Restores a bounded local verification (exec-bit gate) on all three CI OSes; the invariant is checked exactly where it is decided (the committed tree) rather than approximated by the checkout filesystem. |
| A6: Safe Concurrency | 0 | No concurrency changes. |
| A7: Machines First | +1 | Restores a machine-decidable dev-CI state after 9 red runs whose failure signature the triage loop could not even retrieve; also keeps the release gate decidable. |
| A8: Minimal Syntax | 0 | No syntax changes. |
| A9: Cost Visibility | 0 | No resource changes. |
| A10: Composability | +1 | The new `committedMode` helper is reusable by any future test that wants to pin a committed mode bit without platform guards. |
| A11: Structured Failure | +1 | Failure mode is explicit and loud: a missing git tree entry or unexpected mode produces a `t.Fatalf`/`t.Errorf` naming the exact command and expected mode; no silent skip, no platform `if` holes. |
| A12: System Boundary | 0 | No boundary changes. |

**Net Score: +4** → **Decision: Proceed to implementation**

### Hard Violation Check

**These axioms cannot have −1 scores (automatic rejection):**

- [x] A1 (Determinism): No implicit nondeterminism introduced — the opposite: a platform-dependent assertion becomes platform-invariant.
- [x] A3 (Effects): No hidden side effects.
- [x] A4 (Authority): No ambient access granted.
- [x] A7 (Machines First): Not optimizing for human convenience over machine analysis.

### Decision Thresholds

| Net Score | Decision |
|-----------|----------|
| ≥ +2 | ✅ Proceed to implementation |
| 0 to +1 | ⚠️ Needs stronger justification |
| < 0 | ❌ Reject or redesign |
| Any −1 on A1/A3/A4/A7 | ❌ Automatic rejection |

## Problem Statement

dev CI has been red on the `test-windows` job (step "Run Go test suite") for 9 consecutive
runs on `sunholo-data/ailang` dev. First red commit: `d3cf6637d` (PR #2832, Wave 6); last
green: `707e55488`. The triage loop could not retrieve the job log; this session retrieved
it via the GitHub Actions API (job 155515590337 of run 50404568620) and the failing test is:

```
--- FAIL: TestReleaseLinuxAMD64Baseline (0.00s)
    release_baseline_test.go:113: ..\..\tools\ci\verify_linux_amd64_baseline.sh must be executable (mode 666)
FAIL	github.com/sunholo-data/ailang/internal/cihygiene	2.245s
```

**Root cause.** PR #2832 (Wave 6, fix for #2660 — M-LINUX-AMD64-RELEASE-BASELINE) added
`internal/cihygiene/release_baseline_test.go` with this assertion:

```go
// release_baseline_test.go:107-114
scriptPath := filepath.Join("..", "..", "tools", "ci", "verify_linux_amd64_baseline.sh")
info, err := os.Stat(scriptPath)
if err != nil { t.Fatalf(...) }
if info.Mode()&0o111 == 0 {
    t.Errorf("%s must be executable (mode %o)", scriptPath, info.Mode())
}
```

Windows/NTFS checkouts cannot represent Unix exec bits: Go's `os.Stat` on Windows reports
`0666` for every writable regular file, so `info.Mode()&0o111 == 0` is deterministically
true on `windows-latest`, and `TestReleaseLinuxAMD64Baseline` fails on every run of the
Windows Go suite (ci.yml runs `go test -timeout 900s ./...`, build.yml runs the same suite
at `-timeout 1200s`).

**Current State:**
- 9 consecutive red `test-windows` runs: `d3cf6637d` (run 50383151660), `d93246ea`,
  `7ad270fe`, `6c999c28`, `eed03b52`, `e1362edd`, `08d64910`, `f8112caa`, `b405f0c5`
  (run 50404568620) — verified via the Actions API; every one fails the same test.
- `Build windows-latest` (build.yml) is red for the same reason (it runs the full Go suite).
- The failure is a **test bug, not a product bug**: `git ls-tree HEAD` shows the script IS
  committed with mode `100755` (`100755 blob c48ccc1a`), and the Linux `test` job is green
  on the same commits (run 50404568620: job `test` = success).
- The intended invariant is real and worth keeping: release.yml invokes
  `tools/ci/verify_linux_amd64_baseline.sh` directly on its Linux runners, so the committed
  exec bit must not regress.

**Impact:**
- **Release-blocking**: `test-windows` is listed in `tools/ci/release_required_checks.txt`
  (line 15). The release `ci-gate` job polls recorded checks and fails closed, so a red
  `test-windows` blocks every release off any of these commits.
- **Triage noise**: 9 red runs the triage loop could not attribute; deterministic red also
  drowns any *new* Windows-only failure that appears behind it.
- **Documented policy violated**: ci.yml's "Run Go test suite" step comment says: *"If a
  test is genuinely Windows-incompatible (not just slow), fix it or skip it with a
  `// TODO(windows-ci): <reason>` + tracked GH issue."* Wave 6 did neither.

## Goals

**Primary Goal:** Make dev CI green again by fixing the platform-blind executable-bit
assertion so it verifies the actual invariant (the committed git tree mode) on every OS —
zero red runs on the next dev push after the fix lands.

**Success Metrics:**
- `test-windows` job green on the first dev push containing the fix (and stays green).
- `Build windows-latest` job green on the same commit.
- The invariant is still enforced: the test reddens if the committed mode of
  `tools/ci/verify_linux_amd64_baseline.sh` regresses to `100644` (proven by an in-suite
  negative self-test, not by inspection).
- No test is skipped and no platform hole is introduced (the assertion runs identically on
  Linux, macOS, and Windows).
- Linux `test` job and macOS `Build macos-latest` remain green (no regression from the swap).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Assert the **committed git tree mode** (`git ls-tree HEAD --`) instead of the host-filesystem mode (`os.Stat`) | Chooses the mechanism: checks the exact invariant release.yml materializes on Linux, and works on all OSes; the alternative (GOOS skip) leaves a platform hole and keeps an approximate check | human (this doc's approval) | design | low |
| **Fail loudly** when `git`/HEAD is unavailable (no `t.Skip`, no stat fallback) | Repo principle "no silent fallbacks"; a silently skipped assertion would recreate exactly the vacuity this package's other tests self-test against | human (this doc's approval) | design | low |
| **Fix rather than skip** the Windows-incompatible assertion (ci.yml's documented policy offers both) | Skipping would re-green CI but leave the exec-bit invariant unguarded on 1 of 3 CI OSes and keep the stat approximation elsewhere | human (this doc's approval) | design | low |
| Add an **anti-vacuity negative self-test** proving `committedMode` can fail (asserts a known `100644` file reads back `100644`) | The repo culture (see `gate_wiring_test.go` self-tests, `check-` gate self-tests in ci.yml) requires gates to demonstrably redden; without it the helper could silently pass on malformed output | agent | design | low |
| Do **not** touch `internal/pkg/bin_test.go` or `tools/downstream/arm.go` (the other two `Mode()&0o111` sites) | Both are correct for their context (bin_test.go is already GOOS-guarded; arm.go checks a runtime binary on the host OS, not a repo file); changing them is scope creep with regression risk | agent | design | low |
| Drop the `os.Stat` mode assertion entirely (keep only its existence check) vs keeping both | Single-mechanism simplicity: the committed-mode check subsumes the stat-mode check; keeping both duplicates the invariant across two mechanisms that can disagree | agent | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] Mechanism: committed-tree-mode check via `git ls-tree HEAD --` (approved with this doc).
- [x] Failure policy: loud `t.Fatalf` naming the command and the missing prerequisite (git checkout).
- [x] Fix-don't-skip: the assertion stays active on Windows.
- [x] Scope: exactly one test file changed plus a changelog entry; no workflow YAML changes.

## Solution Design

### Overview

Replace the host-filesystem exec-bit assertion in
`TestReleaseLinuxAMD64Baseline` with a platform-independent assertion of the committed git
tree mode. The invariant the test pins (#2660: release.yml's pre-upload verifier script must
be executable) is a property of the **committed tree** — `100755` in git — not of any
particular filesystem's approximation of it. On Linux checkouts the two coincide, which is
why only `test-windows` reddens; on Windows they never coincide, which is why it reddens
deterministically.

A tiny helper (`committedMode`) reads the mode with `git ls-tree HEAD -- <path>`, run with
`cmd.Dir` set to the repo root (git pathspecs are CWD-relative; the test package's working
dir is `internal/cihygiene`). If git or HEAD is unavailable the helper fails loudly —
correct, because every environment that legitimately runs this package already requires a
repo checkout (the package reads `../../.github/workflows/*.yml` unconditionally today).

### Architecture

**Components:**
1. **`committedMode(t *testing.T, repoRelPath string) string`** — helper in
   `internal/cihygiene/release_baseline_test.go` (same file; the package's other tests are
   file-scoped, no shared helper exists to extend — see Verification Log V14). Runs
   `git ls-tree HEAD -- <repoRelPath>` from the repo root, returns the mode token
   (`"100755"`, `"100644"`, `"120000"`…), fatals on error/empty output.
2. **Swapped assertion in `TestReleaseLinuxAMD64Baseline`** — keeps the working-tree
   existence check via `os.Stat` (valid on all platforms), replaces `Mode()&0o111` with
   `committedMode(t, "tools/ci/verify_linux_amd64_baseline.sh") != "100755"` with an error
   message that names the fix path (`git update-index --chmod=+x` / `git add --renormalize`
   guidance).
3. **Anti-vacuity self-test `TestCommittedModeReadsNonExecAs644`** — asserts the helper
   reads back `100644` for a known non-executable committed file (e.g. the test file
   itself), proving the helper's output is real data and that the exec-bit check can fail.

### Implementation Plan

**Phase 1: The fix** (~2 hours)
- [ ] Add `committedMode` helper (imports: `os/exec` added; `filepath`, `strings`, `testing` already imported).
- [ ] Swap the assertion at `release_baseline_test.go:112-114` for the committed-mode check; keep lines 107-111's existence check.
- [ ] `make fmt` then `go test ./internal/cihygiene/...` locally on Linux (must stay green).
- [ ] Locally prove the failure mode: temporarily `git update-index --chmod=-x` the script (do not commit), run the test, observe the new error message, restore. This validates the gate reddens on a real regression without a second commit.

**Phase 2: Anti-vacuity self-test** (~1 hour)
- [ ] Add `TestCommittedModeReadsNonExecAs644` asserting `committedMode` returns `100644` for a known committed regular file (e.g. `internal/cihygiene/release_baseline_test.go`), which also pins the helper's parsing against output-format drift.

**Phase 3: CI round-trips & docs** (~2–4 hours, mostly waiting)
- [ ] Push; verify `test-windows` and `Build windows-latest` green on the fix commit; Linux `test` and macOS `Build macos-latest` stay green.
- [ ] Add `changelogs/unreleased/2026-12-19-v1-1-0-windows-exec-bit-assertion.md` describing the CI fix (mirrors the Wave 6 entry that shipped the test).
- [ ] Move this design doc to `implemented/` after CI confirms (per skill's move script).

### Files to Modify/Create

**New files:**
- `changelogs/unreleased/2026-12-19-v1-1-0-windows-exec-bit-assertion.md` (~8 LOC) — changelog entry.

**Modified files:**
- `internal/cihygiene/release_baseline_test.go` (+~45/−~5 LOC) — helper, swapped assertion, anti-vacuity self-test.

**Explicitly NOT modified:**
- `.github/workflows/ci.yml`, `build.yml`, `release.yml` — the workflows are correct; the test was wrong.
- `internal/pkg/bin_test.go` — already GOOS-guarded, correct.
- `tools/downstream/arm.go` — host-OS binary check, different semantics, not part of this failure.
- `tools/ci/verify_linux_amd64_baseline.sh` — already committed `100755`; the product side of #2660 is fine.

## Examples

### Example 1: The assertion swap

**Before (platform-blind — deterministically red on Windows):**
```go
scriptPath := filepath.Join("..", "..", "tools", "ci", "verify_linux_amd64_baseline.sh")
info, err := os.Stat(scriptPath)
if err != nil {
    t.Fatalf("expected %s to exist: %v", scriptPath, err)
}
if info.Mode()&0o111 == 0 {   // Windows: 0666 & 0o111 == 0 ALWAYS
    t.Errorf("%s must be executable (mode %o)", scriptPath, info.Mode())
}
```

**After (platform-invariant — checks what release runners actually materialize):**
```go
scriptPath := filepath.Join("..", "..", "tools", "ci", "verify_linux_amd64_baseline.sh")
if _, err := os.Stat(scriptPath); err != nil {   // working-tree existence: fine on all OSes
    t.Fatalf("expected %s to exist: %v", scriptPath, err)
}
// Committed mode, not filesystem mode: os.Stat cannot represent Unix exec bits on
// Windows (Go reports 0666 for every writable regular file), which reddened
// test-windows on every run since d3cf6637d. The invariant #2660 pins is the
// committed tree mode that release.yml's Linux runners materialize.
if got := committedMode(t, "tools/ci/verify_linux_amd64_baseline.sh"); got != "100755" {
    t.Errorf("tools/ci/verify_linux_amd64_baseline.sh must be committed with mode 100755 (got %s); "+
        "fix with: git update-index --chmod=+x tools/ci/verify_linux_amd64_baseline.sh", got)
}
```

### Example 2: The helper

```go
// committedMode returns the git tree mode token (e.g. "100755") recorded for
// repoRelPath at HEAD. It shells out instead of reading os.Stat because NTFS
// checkouts cannot represent Unix exec bits (Go reports 0666 for regular
// files), and core.filemode=false / exotic filesystems can lie on POSIX too.
// Fails loudly: this package already requires a repo checkout (it reads
// ../../.github/workflows/*.yml), so a missing git/HEAD is an environment
// error to surface, not a condition to skip.
func committedMode(t *testing.T, repoRelPath string) string {
	t.Helper()
	cmd := exec.Command("git", "ls-tree", "HEAD", "--", repoRelPath)
	cmd.Dir = filepath.Join("..", "..") // repo root; git pathspecs are CWD-relative
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-tree HEAD -- %s: %v (this test requires a git checkout of the repo)", repoRelPath, err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 {
		t.Fatalf("git ls-tree HEAD -- %s: no tree entry at HEAD (file not committed?)", repoRelPath)
	}
	return fields[0]
}
```

### Example 3: Anti-vacuity self-test

```go
// TestCommittedModeReadsNonExecAs644 proves the committedMode gate can see a
// non-executable mode, i.e. TestReleaseLinuxAMD64Baseline's exec-bit assertion
// can actually fail (it is not structurally incapable of reddening).
func TestCommittedModeReadsNonExecAs644(t *testing.T) {
	if got := committedMode(t, "internal/cihygiene/release_baseline_test.go"); got != "100644" {
		t.Errorf("a committed regular file must read back 100644, got %s (helper parsing broken?)", got)
	}
}
```

## Success Criteria

- [ ] `go test ./internal/cihygiene/...` green locally on Linux (existing assertions unchanged).
- [ ] First dev push containing the fix: `test-windows` green (ci.yml) AND `Build windows-latest` green (build.yml).
- [ ] Linux `test` job, `Build macos-latest`, `Build ubuntu-latest` remain green on the same commit.
- [ ] Gate proves it can fail: the temporary `git update-index --chmod=-x` exercise (Phase 1) produces the new `t.Errorf` — recorded in the sprint report.
- [ ] Anti-vacuity self-test `TestCommittedModeReadsNonExecAs644` present and passing.
- [ ] All tests passing (`make test` locally; no other package touched).
- [ ] Changelog entry added under `changelogs/unreleased/`.
- [ ] Documentation updated (this doc moved to `implemented/v1_1_0/` post-verify).

## Testing Strategy

**Unit tests:**
- `TestReleaseLinuxAMD64Baseline` — unchanged workflow-pinning assertions (YAML checks, GOAMD64=v1, matrix pin, step ordering) + the swapped committed-mode assertion.
- `TestCommittedModeReadsNonExecAs644` — new anti-vacuity self-test.

**Integration tests (CI round-trips):**
- ci.yml `test-windows` (windows-latest, full suite, 900s budget) — the actual failing job.
- build.yml `Build windows-latest` / `Build macos-latest` / `Build ubuntu-latest` (full suite, 1200s budget) — the same assertion runs there.

**Manual testing:**
- The Phase-1 temporary `git update-index --chmod=-x` exercise: gate reddens, then restore (no commit of the demoted mode).
- Verify the helper's error path on a non-repo copy: copy the package out of a checkout, confirm loud `t.Fatalf` (not skip/panic).

**Non-Goals for testing:** no new Windows-only harness; no CI workflow changes; no budget changes.

## Verification Log

| # | Claim | Evidence (command / source) | Status |
|---|-------|------------------------------|--------|
| V1 | Failing test is `TestReleaseLinuxAMD64Baseline`, message `release_baseline_test.go:113: ..\..\tools\ci\verify_linux_amd64_baseline.sh must be executable (mode 666)` | GitHub Actions API, run 50404568620 job 155515590337 log — the only `--- FAIL` line in the whole job log | Confirmed |
| V2 | First red commit `d3cf6637d` introduced the assertion | `git log --oneline --follow -- internal/cihygiene/release_baseline_test.go` → exactly one commit: `d3cf6637d` (PR #2832 Wave 6); run 50383151660 (`d3cf6637`) `test-windows` failed step "Run Go test suite", log shows the same `--- FAIL: TestReleaseLinuxAMD64Baseline` | Confirmed |
| V3 | Last green `707e55488` | Actions API: run 50381077357 (head `707e5548`) CI = success | Confirmed |
| V4 | 9 consecutive red dev runs | Actions API run list on dev: 50383151660 (`d3cf6637`), 50394137758 (`d93246ea`), 50398066471 (`7ad270fe`), 50398172866 (`6c999c28`), 50399169982 (`eed03b52`), 50400208378 (`e1362edd`), 50403591249 (`08d64910`), 50404284150 (`f8112caa`), 50404568620 (`b405f0c5`) — all CI failure | Confirmed |
| V5 | Windows `os.Stat` cannot represent exec bits (Go reports 0666 for writable regular files) | Observed directly in the CI failure output `(mode 666)` (V1); consistent with Go's documented Windows FileMode behavior | Confirmed |
| V6 | The script IS committed executable; Linux is green on the same commit | `git ls-tree HEAD -- tools/ci/verify_linux_amd64_baseline.sh` → `100755 blob c48ccc1a`; run 50404568620 job `test` (ubuntu) = success | Confirmed |
| V7 | Only `internal/cihygiene` fails on the Windows run; `internal/pkg` and `tools/downstream` pass | Job 155515590337 log: exactly one `FAIL <pkg>` line (`internal/cihygiene`); `ok ... internal/pkg 54.385s`; `ok ... tools/downstream 0.133s` | Confirmed |
| V8 | `internal/pkg/bin_test.go` guards the identical assertion with a GOOS check (repo precedent the Wave 6 test omitted) | `sed -n '141p' internal/pkg/bin_test.go` → `if runtime.GOOS != "windows" {` around its `Mode()&0o111` check (line 151) | Confirmed |
| V9 | Repo precedent for skipping Windows-incompatible tests exists (5 sites) | `grep -rn "Skip.*Windows" --include="*_test.go" internal/` → `internal/testing/named_test_tempfile_test.go:25`, `internal/smt/parametric_context_test.go:41,63`, `internal/runner/cli_binary_sweep_test.go:16`, `internal/policytool/policytool_test.go:22` | Confirmed |
| V10 | Tests already shell out to git; production Go already uses `ls-tree` | `internal/parser/corpus_astdiff_test.go:107` (`git rev-parse`), `internal/pkg/resolver_git_test.go:21` (`exec.Command("git", ...)`); `internal/mission/iteration/artifacts.go:332` (`Git(ctx, repo, "ls-tree", ...)`) | Confirmed |
| V11 | `git ls-tree HEAD --` works from a shallow checkout (CI uses `fetch-depth: 1`) | Verified in this session's shallow clone: `git ls-tree HEAD -- tools/ci/verify_linux_amd64_baseline.sh` → `100755 blob c48ccc1a...` | Confirmed |
| V12 | `test-windows` is a release-required check (impact = release-blocking) | `tools/ci/release_required_checks.txt:15` → `test-windows`; release.yml `ci-gate` reads this list and fails closed | Confirmed |
| V13 | ci.yml documents the "fix or skip with TODO(windows-ci)" policy | ci.yml "Run Go test suite" step comment, `.github/workflows/ci.yml` (test-windows job) | Confirmed |
| V14 | **Negative-existence:** no shared helper for committed-mode assertions exists in the repo | `grep -rn "ls-tree\|ls-files" --include="*_test.go" internal/ cmd/` → no test-side helper; `internal/cihygiene/` contains only 4 files (gate_wiring, release_baseline, workflow_go_timeout, workflow_timeouts tests) | Confirmed |
| V15 | **Negative-existence:** `release_baseline_test.go` has no Windows guard/skip today | Read of the full file (133 lines): `grep -c "runtime.GOOS\|t.Skip"` → 0; no build tags | Confirmed |
| V16 | git pathspecs are CWD-relative, so the helper must set `cmd.Dir` to repo root | Running `git ls-tree HEAD -- tools/ci/...` from `internal/cihygiene/` returns empty; from repo root returns the entry | Confirmed |
| V17 | No design doc already covers this topic (duplicate gate) | `grep -rln "0o111\|must be executable\|Mode()&" design_docs/` → only unrelated incidental matches (`m-coordinator-route-authority-recovery.md` R3 row about a different resolver test); `grep -rln "release_baseline\|verify_linux_amd64" design_docs/` → empty; create-script auto-search matches were keyword noise (vendor quotes, billing terraform) with no topical overlap | Confirmed |
| V18 | `t.Skip`-style Windows skip is the *policy-permitted* alternative this doc rejects | V9 shows precedent; V13 shows the policy; this doc's High-Impact Decisions table records fix-vs-skip with rationale | Confirmed |

**Claim-class notes:** no AILANG-language claims are made in this doc (the change touches
only a Go test file), so the `ailang check` hard gate does not apply. No new error codes
are proposed (test-side `t.Errorf`/`t.Fatalf` strings only, no `MODxxx`/`PARxxx` allocation).
No conflict surface: the change is confined to `internal/cihygiene` test code, which is
not in the Conflict Surface trigger list (parser/lexer/ast/types/elaborate/iface/codegen/eval/vm/effects/exec.go).

## Deferred Decisions

The following are intentionally left open for the implementer:

- Helper location (same file vs a small `helpers_test.go` in `internal/cihygiene`) — agent may choose.
- Exact `t.Errorf` wording beyond the required elements (committed mode got/want, one-line git fix command) — agent may choose.
- Changelog entry phrasing — agent may choose, mirroring the Wave 6 entry's format.
- Whether the anti-vacuity self-test pins a second non-exec fixture (e.g. a `100644` script under `tools/`) in addition to the test file itself — agent may choose.
- Whether to fold the "why not os.Stat" rationale into the helper's doc comment verbatim or reference this doc — agent may choose.

## Non-Goals

**Not attempted in this feature:**
- Changing ci.yml/build.yml/release.yml or the Windows test budget — the workflows are correct; the 900s/1200s budgets address a different, measured problem (slow cmd/ailang suite).
- Touching `internal/pkg/bin_test.go` or `tools/downstream/arm.go` — both correct in context (V8, Files-to-Modify).
- Adding a go-git dependency or parsing `.git/index` in pure Go — a shell-out to git is the established pattern (V10) and a dependency for one assertion is over-engineering.
- A repo-wide lint gate for mode-bit assertions in tests — noted as Future Work; three sites do not justify a gate yet.
- Fixing the triage loop's log-retrieval failure — the coordinator's own lane; this doc records that the log IS retrievable via the Actions API with the fleet bot credential.

## Timeline

**Day 1** (~4 hours active, ~2–4 hours CI waiting):
- Phase 1: Fix + local verification (2h)
- Phase 2: Anti-vacuity self-test (1h)
- Phase 3: Push, CI round-trips, changelog, doc move (1h active)

**Total: ~0.5–1 day** (this is a single-file test fix; the estimate is dominated by CI
round-trip latency, not implementation).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| `git` unavailable in an exotic test environment (source tarball) | Low | Loud `t.Fatalf` naming the prerequisite; the package already hard-requires repo layout (unconditionally reads `../../.github/workflows/*.yml`), so no legitimate environment is lost. Documented fail-loud per the no-silent-fallbacks principle. |
| `ls-tree` output format drift | Low | Format (`<mode> <type> <sha>\t<path>`) has been stable since git's inception; the anti-vacuity self-test pins the parser against drift (Phase 2). |
| Helper masks a *real* working-tree exec-bit loss (committed 100755 but checkout demoted) | Low | On Linux CI the checkout materializes the committed mode; a local-only demotion is not a regression CI must catch, and the release gate re-materializes from the tree. The pre-fix stat check was strictly weaker (it missed core.filemode=false). |
| Sprint lands concurrently with other `release_baseline_test.go` edits | Low | Single file, single package; the sprint is a ~50-LOC diff — trivial rebase. |
| Fix commit's own CI run fails on something else, muddying the "green" signal | Med | Verify the named jobs (`test-windows`, `Build windows-latest`) specifically, not just the run-level conclusion; 9-run history means any other red would be a new, separate finding. |

## Related Documents

**Motivating context:**
- [design_docs/planned/v1_0_0/m-v1-release-gates.md](../v1_0_0/m-v1-release-gates.md) — the release gate that makes `test-windows` red release-blocking; §1 documents `ci-gate`'s fail-closed required-checks read of `tools/ci/release_required_checks.txt`.
- [changelogs/unreleased/2026-12-18-v1-1-0-wave6-p1-batch.md](../../../changelogs/unreleased/2026-12-18-v1-1-0-wave6-p1-batch.md) — the Wave 6 entry that shipped #2660 (and, with it, this test).
- [design_docs/implemented/v0_35_3/m-coordinator-windows-package-timeout-headroom.md](../implemented/v0_35_3/m-coordinator-windows-package-timeout-headroom.md) — prior art for Windows test-suite budget policy; shows the repo's convention for documenting Windows-specific test constraints.

**Related issues/PRs:** #2660 (the fix the test pins), #2832 (introduced the red), CI run
50404568620 / job 155515590337 (evidence), 50383151660 (first red), 50381077357 (last green).

**Note on auto-search:** the create-script's neural/SimHash auto-search returned high scores
for unrelated docs (vendor-policy quotes, billing Terraform, CLI args) — keyword noise from
"windows"/"args". A targeted sweep for `0o111` / `must be executable` / `Mode()&` /
`release_baseline` / `verify_linux_amd64` across `design_docs/` found no prior coverage of
this topic (V17); this doc is genuinely new.

## Quorum Record (optional pre-sprint step — degraded, recorded per skill contract)

The optional `ailang design-review` quorum was attempted on 2026-12-19 and degraded to
0 reviewers — never a silent pass, both recorded by name:

| Reviewer | Provider | Absent reason |
|----------|----------|---------------|
| `gpt5-6-sol` | openai | `auth` — OPENAI_API_KEY not set in this executor's environment |
| `gemini-3-1-pro` | gemini (Vertex ADC) | `unreachable` — 403 `aiplatform.endpoints.predict` on project `ailang-dev` |

Controller verdict stands in for the missing reviewers: **pass**, on the strength of the
18-row Verification Log (V1–V18) — every load-bearing claim, including both
negative-existence premises (V14, V15), carries a command or log citation produced in
this session rather than an inference. Human approval remains the gate; this doc does not
land without it.

## References

- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- Go `os.FileMode` Windows behavior — corroborated by the observed CI failure output `(mode 666)` (V1, V5)
- `tools/ci/release_required_checks.txt` — the release gate's required-check list (V12)
- ci.yml test-windows step comment — the "fix it or skip it with TODO(windows-ci)" policy (V13)

## Future Work

- A `cihygiene` lint gate flagging `Mode()&` assertions on repo files in `*_test.go` without a platform story (three sites today; a fourth would justify it).
- The triage loop's inability to retrieve `test-windows` job logs — the coordinator lane should adopt the Actions-API log retrieval used to produce this doc's evidence.
- `Build windows-latest` budget parity with ci.yml's `test-windows` (1200s vs 900s) — measurement exists, alignment is cosmetic.

---

**Document created**: 2026-12-19
**Last updated**: 2026-12-19
**Author**: design-doc-creator (coordinator task task-e0d8a41f)
