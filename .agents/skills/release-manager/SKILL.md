---
name: release-manager
description: Create new AILANG releases with version bumps, changelog updates, git tags, and CI/CD verification. Use when user says "ready to release", "create release", mentions version numbers, or wants to publish a new version.
---

# AILANG Release Manager

Create a complete AILANG release with version bump, changelog update, git tag, and CI/CD verification.

## Current State

- **Current version**: !'cat std/VERSION'
- **Branch**: !'git branch --show-current'
- **Latest tag**: !'git describe --tags --abbrev=0 2>/dev/null || echo "no tags"'
- **Working directory**: !'git status --short | head -5'
- **Recent commits since last tag**: !'git log $(git describe --tags --abbrev=0 2>/dev/null)..HEAD --oneline 2>/dev/null | head -10'
- **GitHub auth**: !'gh auth status 2>&1 | grep "Logged in" | head -1'
- **Active changelog**: !'ls changelogs/ | grep current 2>/dev/null'

> **Use the data above first.** Only re-run these commands manually if the injected context is empty or you need to refresh after making changes.

## Changelog Architecture

**The changelog is split into themed files in `changelogs/`:**
- Root `CHANGELOG.md` is an index file with links to archives
- Active changelog entries go in the file matching the current major.minor version (e.g., `changelogs/v0.32-current.md`)
- When releasing a new major version, create a new `changelogs/vX.Y-<theme>.md` file
- All changelog files are indexed by `ailang docs search`

**To find the active changelog file:**
```bash
ls changelogs/ | grep current  # Currently: v0.32-current.md
```

**When writing changelog entries**, write a **fragment**: `changelogs/unreleased/YYYY-MM-DD-<slug>.md`, one or more `### ...` sections (format: `changelogs/unreleased/README.md`). Never edit root `CHANGELOG.md`; do not add new entries directly to the active file either. Every PR adding at the same line under `## [Unreleased]` conflicted with every other open PR, and each rebase restarted a 25–45 min CI run. Step 1.5 folds the fragments into the active file.

## Quick Start

**Most common usage:**
```bash
# User says: "Ready to release v0.3.14"
# This skill will:
# 1. Run pre-release checks, fold the changelog, bump the version
# 2. Push the release commit to dev and wait for CI
# 3. Tag ailang: publishes the CLI binaries, nothing in the cloud
# 4. Bump the pin in ailang-ops and tag THAT repo: deploys TEST and the live registry validator
# 5. Promote the ailang-ops version to prod, then update the executor pin
# 6. Verify, close issues, broadcast
```

**Two repos, two tags (since 2026-12, M-PLATFORM-SPLIT Stage 3C).** The tag in this repo releases
the CLI. The cloud images are built from private `sunholo-data/ailang-ops`, which pins an AILANG
release in `go.mod` and has its own version numbers. When you ask for approval to release, say that
the cloud step also ships whatever else has landed in `ailang-ops`, and list those commits.

## When to Use This Skill

Invoke this skill when:
- User says "ready to release", "create release", "publish release"
- User mentions a specific version number (e.g., "v0.3.14")
- User asks about release process or workflow
- After completing a sprint and code is ready to ship

## Available Scripts

### `scripts/pre_release_checks.sh`
Run all pre-release verification checks before making any changes.

**Usage:**
```bash
.claude/skills/release-manager/scripts/pre_release_checks.sh
```

**What it checks:**
1. Test suite passes (`make test`)
2. Linting passes (`make lint`)
3. No files exceed 800 lines (`make check-file-sizes`)

**Output:**
```
Running pre-release checks...

1/3 Running test suite...
  ✓ Tests passed

2/3 Running linter...
  ✓ Linting passed

3/3 Checking file sizes...
  ✓ File sizes OK (all files ≤800 lines)

✓ All pre-release checks passed!
Ready to proceed with release.
```

**Exit codes:**
- `0` - All checks passed
- `1` - One or more checks failed (see logs in /tmp/pre_release_*.log)

### `scripts/check_implemented_docs.sh <version>`
Verify all implemented design docs are documented in CHANGELOG.

**Usage:**
```bash
.claude/skills/release-manager/scripts/check_implemented_docs.sh 0.5.10
```

**What it checks:**
1. Finds all design docs in `design_docs/implemented/vX_Y_Z/`
2. Verifies each feature doc is referenced in CHANGELOG.md
3. Skips sprint plans and analysis docs (implementation artifacts)

**Exit codes:**
- `0` - All feature docs are in CHANGELOG
- `1` - Some docs are missing from CHANGELOG

### `scripts/post_release_checks.sh <version>`
Verify release was created successfully on GitHub.

**Usage:**
```bash
.claude/skills/release-manager/scripts/post_release_checks.sh 0.3.14
```

**What it checks:**
1. Git tag exists (`git tag -l v0.3.14`)
2. GitHub release exists (`gh release view v0.3.14`)
3. All platform binaries present (Darwin x64/ARM64, Linux, Windows)
4. Latest CI run passed

### `scripts/update_version_constants.sh <version>`
Update website version constants to the new release version.

**Usage:**
```bash
.claude/skills/release-manager/scripts/update_version_constants.sh 0.5.7
```

**What it updates:**
- `docs/src/constants/version.js` - STABLE_RELEASE and ACTIVE_PROMPT

**Output:**
```
Updating docs/src/constants/version.js...
  STABLE_RELEASE: v0.5.6 → v0.5.7
  ACTIVE_PROMPT: v0.5.2 → v0.5.2
✓ Updated docs/src/constants/version.js
```

### `scripts/collect_closable_issues.sh <version> [--close] [--json]`
Find GitHub issues that can be closed with this release.

**Uses `ailang messages` GitHub integration** for efficient issue discovery.

**Usage:**
```bash
.claude/skills/release-manager/scripts/collect_closable_issues.sh 0.5.9
.claude/skills/release-manager/scripts/collect_closable_issues.sh 0.5.9 --close
.claude/skills/release-manager/scripts/collect_closable_issues.sh 0.5.9 --json
```

**What it scans:**
1. **GitHub sync** - Runs `ailang messages import-github` to sync latest issues
2. **ailang messages** - Queries local message database for GitHub-linked issues
3. Commits since last tag for issue references (Fixes #123, Closes #456, etc.)
4. CHANGELOG.md entry for the version
5. Design docs in `design_docs/implemented/vX_Y_Z/` and `design_docs/planned/vX_Y_Z/`
6. Keyword matching between message content and CHANGELOG

**Options:**
- `--close` - Actually close the issues via `gh issue close`
- `--json` - Output JSON format for including in release notes

For output examples, see [`resources/script_examples.md`](resources/script_examples.md).

**Note:** When closing issues (`--close`), the script also marks the corresponding `ailang messages` as read via `ailang messages ack`.

**Deduplication:** `ailang messages import-github` checks existing issues by number before importing - issues are never duplicated.

**Alternative: Auto-close via commits** - Instead of using `--close`, include `Fixes #123` in the release commit message. GitHub will auto-close issues when the commit is merged to the default branch.

### `scripts/close_issues_with_references.sh <version> <issue> [section]`
Close a GitHub issue with proper release references (URLs, commits, design docs).

**Usage:**
```bash
.claude/skills/release-manager/scripts/close_issues_with_references.sh 0.5.10 29
.claude/skills/release-manager/scripts/close_issues_with_references.sh 0.5.10 29 'M-STRING-CONVERT'
```

**What it does:**
1. Gets release URL and commit hash for the version
2. Extracts relevant CHANGELOG section (auto-detects or uses provided section name)
3. Finds related design doc if exists
4. Generates a comprehensive closing comment with all references
5. Prompts for confirmation, then closes the issue

**For more details:** See [`resources/issue_closure_guide.md`](resources/issue_closure_guide.md)

### `scripts/broadcast_release.sh <version> [--include-issues]`
Broadcast release notification with changelog to all projects.

**Usage:**
```bash
.claude/skills/release-manager/scripts/broadcast_release.sh 0.4.5
.claude/skills/release-manager/scripts/broadcast_release.sh 0.4.5 --include-issues
```

**Options:**
- `--include-issues` - Include list of closed/closable GitHub issues in the notification

**What it does:**
1. Extracts the changelog entry for the given version
2. Optionally collects related GitHub issues (using `collect_closable_issues.sh`)
3. Creates a structured release notification message with changelog and closed issues
4. Broadcasts to the user inbox (global notification point)
5. Projects receive notification when they check their inbox

## Release Workflow

### 1. Pre-Release Verification (CRITICAL)

**Run checks BEFORE making any changes:**
```bash
.claude/skills/release-manager/scripts/pre_release_checks.sh
```

**If checks fail:**
- Tests failing → Fix tests first
- Linting failing → Run `make fmt` or fix issues
- File sizes failing → Use `codebase-organizer` agent to split large files
- **DO NOT proceed until all checks pass**

### 1.5. Fold Changelog Fragments (REQUIRED, before anything reads the active file)

```bash
scripts/changelog_fold.sh          # inserts changelogs/unreleased/*.md newest-first under ## [Unreleased], git rm's them
git diff --stat changelogs/        # the active file grew; the fragments are staged as deleted
```

It refuses (exit 1) on a malformed fragment, or when the active file has no `## [Unreleased]` heading.
Fix the fragment rather than working around it. Run it BEFORE step 3 renames `## [Unreleased]`,
otherwise the fragments have no heading to land under. The fold is part of the release commit.

### 1.6. Stable surface and accepted breaks (final releases)

`make check-stable-surface` must be green (CI `checks`). Put every break accepted since the
last final release in the release notes, then delete entries for older baselines:
`git diff "$(git describe --tags --abbrev=0 --exclude='*-*')" -- stability/overrides.yaml`

### 2. Verify Implemented Design Docs (CRITICAL)

**Check that all implemented features are documented:**
```bash
.claude/skills/release-manager/scripts/check_implemented_docs.sh X.X.X
```

**This checks `design_docs/implemented/vX_Y_Z/` against CHANGELOG:**
- Every feature doc should have a CHANGELOG entry
- Sprint plans and analysis docs are skipped (implementation artifacts)
- If docs are missing from CHANGELOG, add entries before proceeding

**If docs are missing:**
- Read each missing doc to understand the feature
- Add appropriate entry to `changelogs/v0.32-current.md` under the version header
- Include: problem, solution, files changed, design doc link

### 3. Update Version in Documentation

**Run the version update script:**
```bash
.claude/skills/release-manager/scripts/update_version_constants.sh X.X.X
```

**Also update these files manually:**
- **changelogs/v0.32-current.md**: Insert `## [vX.X.X] - YYYY-MM-DD` directly BELOW `## [Unreleased]`,
  keeping the (now empty) `## [Unreleased]` heading. `make check-changelog` (CI) fails without it —
  the next fold has nowhere to land (v0.54.16 renamed it and went red).
- **Note:** Root `CHANGELOG.md` is now an index file linking to themed archives in `changelogs/`
- **std/VERSION**: Change to `vX.X.X` (used by stdlib resolver for version checking)

**The script automatically updates:**
- **docs/src/constants/version.js** - Website STABLE_RELEASE and ACTIVE_PROMPT

### 4. Post-Update Verification (CRITICAL)

**Run checks AGAIN after documentation changes:**
```bash
make test
make lint
```

If either fails, fix before committing.

### 4. Commit Changes

```bash
git add changelogs/ std/VERSION docs/src/constants/version.js
git commit -m "Release vX.X.X"
```

### 5. Push dev, wait for CI, then tag

**CRITICAL: Tag MUST be on the dev branch. Never tag a divergent commit.**

```bash
# 1. Push the release commit and wait for its CI
git push origin dev
gh run list --commit "$(git rev-parse HEAD)"

# 2. Tag that same commit, and check the tag is on it
git tag -a vX.X.X -m "Release vX.X.X"
git describe --tags --exact-match HEAD  # Must output "vX.X.X"

# 3. VERIFY binary version matches BEFORE pushing the tag
make install
ailang --version  # Must show "AILANG vX.X.X"

# 4. Push the tag
git push origin vX.X.X
```

If `dev` moved on while CI ran, tag the release commit itself, not the new head.

**Main checkout dirty or behind?** Do the release in a detached worktree of `origin/dev`
(`git worktree add --detach <dir> origin/dev`) and push with `git push origin HEAD:refs/heads/dev`.
Leave other sessions' uncommitted files alone.

**Editing this guide?** Run `tools/launchd/sync-agents-skills.sh` in the same commit; CI fails if the
`.agents/` copy differs.

**Use `make install` for step 3 — do not hand-roll the ldflags.** The version
symbol lives at `github.com/sunholo-data/ailang/pkg/version.Version`, not
`main.Version` (see `Makefile` `LDFLAGS` and `.github/workflows/release.yml`).
This step previously documented `-X main.Version=…`, which silently sets nothing:
the binary reports `AILANG dev` while `Commit:` still looks right, because Go
stamps the commit automatically from VCS info. That makes the check read as a
release-blocking failure on a perfectly good tag. (Hit during v0.31.0.)

**A `-dirty` suffix here is expected when the working tree has unrelated
uncommitted files** (e.g. an in-flight mission-control iteration). `make install`
stamps `git describe --tags --always --dirty`. Only the version core must match —
`v0.31.0-dirty` is a pass. Released binaries never carry it: `release.yml` derives
`VERSION=${GITHUB_REF#refs/tags/}` from the tag itself on a clean checkout.

**If `git describe` doesn't show the expected version:**
- The tag is on a different commit than HEAD — DELETE the tag and re-tag on HEAD
- `git tag -d vX.X.X` then start step 5 again
- **NEVER push a tag that diverges from the dev branch**

**What went wrong with v0.9.0:** The tag was placed on a commit not on `dev` (a WASM fix commit on a side branch). `dev` kept advancing, so `git describe --tags` couldn't find the tag as an ancestor — the binary reported `v0.8.1.1` instead of `v0.9.0`.

### 7. Monitor the CLI release

`release.yml` first waits (up to 90 min) for every check in `tools/ci/release_required_checks.txt`
to be green on the tagged commit. That list includes the per-OS jobs of `Build and Release`, which
have taken 45–77 min on a busy queue, so a green `CI` run alone does not mean the release can build.
Nothing is published if a check is red.

```bash
gh run list --workflow=release.yml --limit 3
gh run watch <run-id>
```

A known flake: re-run the failed job, then re-run the release workflow.

### 7.5. Reindex μRAG Corpora (REQUIRED)

After the tag pushes and CI publishes the release, refresh the brain corpora
that back micro-rag (μRAG). The indexer always resolves the **active prompt
version** at runtime — never pin a version anywhere — and `--reset` ensures
the new release replaces stale chunks rather than layering on top of them.

```bash
make brain-index-syntax-reset
```

**Acceptance check:**
- Output reports indexed chunk counts for `ailang-syntax`, `ailang-builtins`,
  `ailang-examples`.
- `ailang cache stats` shows non-zero counts for all three namespaces.
- Sample probe: `ailang cache search --namespace ailang-syntax --limit 1 "string interpolation"`
  returns a chunk whose `[version:vX.Y.Z]` tag matches the new release.

If the indexer fails (e.g. "could not resolve active prompt version"),
**do not skip this step** — investigate and fix before the release is
considered complete. The post-release skill will re-verify.

### 7.6. Release the cloud images from `ailang-ops` (REQUIRED)

The public MCP docs server (`mcp.ailang.sunholo.com`), coordinator, dashboard and agent images keep
serving the **previous** AILANG version until this is done; agents then get `unknown_version` for the
new release. The tag in this repo does not touch them. Full picture: `resources/cloud-release.md`.

**1. Bump the pin.** Once the GitHub release is published, the hourly `AILANG version bump` workflow
in `ailang-ops` opens a PR from `chore/ailang-vX.Y.Z`. To start it now:

```bash
gh workflow run ailang-bump.yml -R sunholo-data/ailang-ops
gh pr list -R sunholo-data/ailang-ops --head chore/ailang-vX.Y.Z
```

It starts CI on the branch by hand, so check that run rather than the PR's checks:
`gh run list -R sunholo-data/ailang-ops --branch chore/ailang-vX.Y.Z`. Merging deploys dev only.

**2. See what else would ship**, and which builds are already running:

```bash
cd ../ailang-ops && git fetch --tags origin
git log --oneline "$(git tag -l 'v*' --sort=-v:refname | head -1)"..origin/dev
gcloud builds list --project=ailang-multivac-deploy --region=europe-west3 --limit=5 \
  --sort-by=~createTime \
  --format="value(id,status,createTime,substitutions.TRIGGER_NAME,substitutions.TAG_NAME)"
```

Let a running `ailang-core-release` build finish first: two at once would both deploy test.
Check that the `ailang-ops-dev` build of the commit you will tag **succeeded**; it builds the same images,
and GitHub CI does not. (v1.9.0: it had failed on a Docker Hub timeout, noticed only after tagging.)

**3. Tag `ailang-ops`** on the merged commit, once its CI is green. Use the AILANG version if it is
free there, otherwise the next free `vX.Y.Z`; the two need not match.

```bash
git tag -a vA.B.C -m "Release vA.B.C" <merged-sha> && git push origin vA.B.C
```

⚠️ **A final `ailang-ops` tag is not test-only.** It also fires `ailang-registry-validator-release`,
which redeploys the one **live** package registry (`registry.ailang.sunholo.com`) with no promote
step. An `-rc.N` tag does not. Get the user's approval before pushing a final tag.

`ailang-core-release` then builds all 19 images, deploys test and runs the smoke gate, which requires
the test MCP to serve the AILANG version pinned in `go.mod`. It **stops at test**.

`scripts/release.sh tag ailang` in ailang-multivac tags **this** repo; it cannot tag `ailang-ops`.

### 7.7. Promote to prod (REQUIRED, manual)

Use the **`ailang-ops`** version. From the ailang-multivac checkout:

```bash
scripts/release.sh promote core vA.B.C --dry-run       # refuses unless the release build
YES=1 scripts/release.sh promote core vA.B.C           # SUCCEEDED and all 19 :vA.B.C exist
```

**`YES=1` is required whenever you are not typing at a terminal** (an agent session, CI); without it
the promote refuses. `--dry-run` skips that prompt, so a passing dry run does not prove the real
command went ahead. Both commands only start a Cloud Build: wait for the build itself.

**Acceptance check** — prints the AILANG version, not the `ailang-ops` one:
```bash
curl -s -X POST -H "Content-Type: application/json" -d '{}' \
  https://mcp.ailang.sunholo.com/api/mcp/ailang_versions | python3 -c \
  "import sys,json; print('latest:', json.load(sys.stdin)['result']['latest'])"
```

### 7.8. Update the executor pin (REQUIRED after every promote)

Promote rolls `ailang-executor-mcp-oauth` to the new image, but Terraform pins it by version. Until the
pin is updated, the next prod config apply **puts the older image back**, with its bugs. In
ailang-multivac, set `executor_mcp_image_tag` in `terraform/environments/prod/terraform.tfvars` to the
**`ailang-ops`** version you promoted (`vA.B.C`).

Branch from `origin/prod`, never from `dev`: `dev` carries commits that are not released to prod.

```bash
git fetch origin && git worktree add --detach <dir> origin/prod && cd <dir>
# edit the one line, then check that `git diff` shows only that line
git commit -am "prod: pin executor-mcp to vA.B.C, the running image"
git push origin HEAD:refs/heads/prod-executor-vA.B.C
gh pr create --base prod --head prod-executor-vA.B.C --fill
```

Merging the PR **applies Terraform to prod** (`ailang-multivac-config-prod`), so include this step when
you ask for approval to release. Make the same one-line commit on `dev`. Then check the build: its plan
must say `0 to add, 1 to change, 0 to destroy`, and the service must run the pinned tag, not `:latest`:

```bash
gcloud run services describe ailang-executor-mcp-oauth --project=ailang-multivac \
  --region=europe-west1 --format='value(spec.template.spec.containers[0].image)'
```

### 8. Collect and Close Related Issues

**Find issues that can be closed with this release:**
```bash
.claude/skills/release-manager/scripts/collect_closable_issues.sh X.X.X
```

**Review the suggested issues, then close them:**
```bash
.claude/skills/release-manager/scripts/collect_closable_issues.sh X.X.X --close
```

The script scans commits, CHANGELOG, and design docs for issue references, and matches open issues against CHANGELOG keywords.

### 9. Verify Release

**Use the verification script:**
```bash
.claude/skills/release-manager/scripts/post_release_checks.sh X.X.X
```

Or manually:
```bash
gh release view vX.X.X
```

Expected binaries (each with `.sha256`, `.sig` and `.pem`):
- darwin.arm64.ailang.tar.gz (macOS Apple Silicon)
- darwin.x64.ailang.tar.gz (macOS Intel)
- linux.x64.ailang.tar.gz, linux.arm64.ailang.tar.gz
- win32.x64.ailang.zip (Windows)

### 10. Broadcast Release Notification

**Notify all projects about the new release:**
```bash
.claude/skills/release-manager/scripts/broadcast_release.sh X.X.X
```

This extracts the changelog entry for the version and broadcasts it to the user inbox.
External projects will see the notification when they check their inbox.

**What gets broadcast:**
- Version number and release date
- Full changelog section (Added, Changed, Fixed, etc.)
- Link to GitHub release page

### 11. Handle CI Failures

If CI fails after push:
```bash
# Check logs
gh run list --workflow=CI --limit 3
gh run view <run-id> --log-failed

# Fix issues
# Commit fixes
git commit -m "Fix CI: <issue>"
git push
```

### 12. Summary

Show user:
- ✓ Version vX.X.X released
- ✓ Git tag created
- ✓ Release URL: https://github.com/sunholo-data/ailang/releases/tag/vX.X.X
- ✓ CI workflow status
- ✓ `ailang-ops` version tagged, and the AILANG version prod now serves (or: cloud step not done)
- ✓ Executor pin in ailang-multivac updated and applied (§7.8)
- ✓ Related GitHub issues closed (if any)
- ✓ Release notification broadcast to projects
- **Next step**: Run `post-release` skill to update benchmarks and dashboard

## Resources

### Release Checklist
See [`resources/release_checklist.md`](resources/release_checklist.md) for complete step-by-step checklist.

### Issue Closure Guide
See [`resources/issue_closure_guide.md`](resources/issue_closure_guide.md) for how to properly close GitHub issues with:
- Release URLs and commit references
- CHANGELOG excerpts
- Design doc links
- Best practices for closing comments

## Prerequisites

- Working directory must be clean, or release from a clean worktree (step 5)
- Current branch should be `dev` or `main`
- All tests must pass (`make test`)
- All linting must pass (`make lint`)
- No files exceed 800 lines (`make check-file-sizes`)

## Version Format

Semantic versioning: `MAJOR.MINOR.PATCH`
- Examples: `0.0.9`, `0.1.0`, `1.0.0`

## Prompt Version Consistency

After release, verify both prompt registries are consistent:
- `prompts/versions.json` — syntax teaching prompts (`ailang prompt`)
- `prompts/devtools/versions.json` — dev tools reference (`ailang devtools-prompt`)

Both are embedded in the binary via `//go:embed all:prompts`. New toolchain features should be reflected in the devtools prompt.

## ailang_bootstrap Plugin Sync

The user-facing Claude Code marketplace lives in the sibling repo `ailang_bootstrap` ([`.claude-plugin/marketplace.json`](../../../../ailang_bootstrap/.claude-plugin/marketplace.json)). It mirrors a small set of LSP plugins from this repo so end users get them via their bootstrap install.

**Plugins mirrored**: `ailang-lsp` (sourced at `ailang_bootstrap/plugins/ailang-lsp/`).

**On every release, verify the mirrored plugin is byte-identical to this repo's:**

```bash
# Compare and resync if drift detected (typically only the version field bumps).
diff -q .claude/plugins/ailang-lsp/.lsp.json \
        ../ailang_bootstrap/plugins/ailang-lsp/.lsp.json
diff -q .claude/plugins/ailang-lsp/.claude-plugin/plugin.json \
        ../ailang_bootstrap/plugins/ailang-lsp/.claude-plugin/plugin.json

# If diff reports differences:
cp .claude/plugins/ailang-lsp/.lsp.json \
   ../ailang_bootstrap/plugins/ailang-lsp/.lsp.json
cp .claude/plugins/ailang-lsp/.claude-plugin/plugin.json \
   ../ailang_bootstrap/plugins/ailang-lsp/.claude-plugin/plugin.json
# Then commit in ailang_bootstrap.
```

**The `ailang-go-lsp` plugin is NOT mirrored** — it's developer-facing (only useful when working ON the AILANG Go implementation), so it stays in this repo's `ailang-tools` marketplace only.

## Common Issues

### Tests Fail Before Release
**Solution**: Fix tests first, don't skip this step.

### Linting Fails
**Solution**: Run `make fmt` to auto-format, or fix manually.

### File Size Check Fails
**Solution**: Use `codebase-organizer` agent to split large files before releasing.

### CI Fails After Push
**Solution**: Check logs with `gh run view <run-id> --log-failed`, fix, commit, push again.

### Release Missing Binaries
**Solution**: The release is a draft until every build has finished. Check `gh run list --workflow=release.yml`.

## Progressive Disclosure

This skill loads information progressively:

1. **Always loaded**: This SKILL.md file (YAML frontmatter + workflow overview)
2. **Execute as needed**: Scripts in `scripts/` directory (validation, verification)
3. **Load on demand**: `resources/release_checklist.md` (detailed checklist)

Scripts execute without loading into context window, saving tokens while providing automation.

## Notes

- This skill follows Anthropic's Agent Skills specification (Oct 2025)
- Scripts handle verification automatically
- Always run pre-release checks BEFORE making changes
- Always run post-update checks AFTER documentation changes
- Use post-release skill after successful release for benchmarks and dashboard
