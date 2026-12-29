# Release Checklist

## Pre-Release (REQUIRED)

- [ ] All tests pass (`make test`)
- [ ] All linting passes (`make lint`)
- [ ] No files exceed 800 lines (`make check-file-sizes`)
- [ ] **Final release after an rc:** `make soak-report` shows 7 green days in a row on dev
      (it names why each red day was red: regression, once, flake or external)
- [ ] Last nightly `Race` workflow (`.github/workflows/race.yml`): no race in the language
      core (`make race-core` locally if in doubt)
- [ ] Working directory is clean, or release from a clean worktree of `origin/dev`

## Version Updates

- [ ] `scripts/changelog_fold.sh`, then add `## [vX.X.X] - YYYY-MM-DD` below `## [Unreleased]`
      in the active `changelogs/` file (keep the empty `[Unreleased]` heading)
- [ ] `std/VERSION` is `vX.X.X`
- [ ] `scripts/update_version_constants.sh X.X.X` (in this skill)

## Post-Update Verification (REQUIRED)

- [ ] `make test`, `make lint`, `make check-changelog`, `make check-stable-surface`

## Release the CLI (this repo)

- [ ] `git add changelogs/ std/VERSION docs/src/constants/version.js`
- [ ] Commit `Release vX.X.X`, push to `dev`, wait for CI on that commit
- [ ] Annotated tag on that same commit, then push the tag
- [ ] `release.yml` finished (it waits for the per-OS builds, up to 90 min)
- [ ] `scripts/post_release_checks.sh X.X.X` passes and the release is not a draft

## Release the cloud (`ailang-ops`, then prod)

- [ ] Bump PR `chore/ailang-vX.X.X` in `ailang-ops`: CI green, merged
- [ ] Listed the other `ailang-ops` commits that will ship; user approved
- [ ] No other `ailang-core-release` build is running
- [ ] Tagged `ailang-ops` (a final tag also redeploys the live package registry)
- [ ] `ailang-core-release` build SUCCESS, including the smoke gate
- [ ] `promote core <ailang-ops version>` build SUCCESS
- [ ] `mcp.ailang.sunholo.com` reports AILANG `X.X.X`
- [ ] `executor_mcp_image_tag` set to the `ailang-ops` version on ailang-multivac `prod` (and `dev`), config build
      SUCCESS (`cloud-release.md`, "Executor pin")

## If CI Fails

- [ ] Check logs: `gh run view <run-id> --log-failed`
- [ ] Fix issues (likely formatting or linting)
- [ ] Commit fixes with clear message
- [ ] Push again
- [ ] Verify all checks pass

## Final Steps

- [ ] Confirm release URL: https://github.com/sunholo-data/ailang/releases/tag/vX.X.X
- [ ] Note next step: Run post-release skill for benchmarks and dashboard

## Version Format

Semantic versioning: `MAJOR.MINOR.PATCH`
- Examples: `0.0.9`, `0.1.0`, `1.0.0`
