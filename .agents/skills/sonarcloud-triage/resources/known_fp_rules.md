# Known false-positive / safe rules

Standing decisions per SonarCloud rule for `sunholo-data_ailang`. The `Comment` column
is the **exact text to paste** when marking the rule via `mark_safe.sh` or `mark_fp.sh` —
it becomes the audit-trail entry on SonarCloud, so reviewers later understand why.

Add to this list whenever a new rule is triaged. Never bulk-mark a rule that isn't
listed here (or listed as `Review required`).

## Hotspots — bulk via `mark_safe.sh RULE_KEY "comment"`

| Rule | Scope | Verdict | Comment |
|------|-------|---------|---------|
| `go:S2245` | `internal/observatory/seed.go` (math/rand) | **Safe** | Deterministic seeding for reproducible benchmarks; crypto/rand would break reproducibility. |
| `go:S4036` | `cmd/ailang/`, `internal/daemon/` (exec from PATH) | **Safe** | Running known system/dev tools (launchctl, git, go, ailang) from PATH is standard for a developer CLI and daemon installer. |
| `typescript:S4036` | `internal/executor/opencode/plugins/` (spawnSync from PATH) | **Safe** | `spawnSync("ailang", ...)` in OpenCode plugin — running the ailang CLI from PATH, same rationale as go:S4036. |
| `go:S1313` | `internal/apiserver/`, `internal/effects/stream_context.go` | **Safe** | Localhost / example IP constants, not secrets. |
| `typescript:S5852` | `ui/src/.../evolutionTreeUtils.ts`, `smartLabel.ts` | **Safe** | ReDoS bounded by internal event-label inputs; never receives user content. |
| `typescript:S2245` | `ui/src/.../useEventQueue.ts` | **Safe** | Math.random used for UI jitter/debounce, not security-sensitive. |
| `go:S4507` | `cmd/ailang/main_run.go:154` | **Safe** | Opt-in CLI flag for pprof; standard Go CLI debug feature pattern. |
| `go:S5445` | `internal/coordinator/worktree.go:49`, `cmd/ailang/eval_suite.go:535` | **Safe** | Intentional shared workspace paths; coordinator runs in single-tenant contexts. |
| `go:S2077` | `internal/observatory/`, `internal/messaging/inbox.go`, `internal/coordinator/store_sqlite.go` | **Safe (spot-checked)** | Dynamic SQL uses internal enum/dimension whitelists for column/table names; user inputs always go through `?` placeholders. Spot-checked store_sqlite.go:338 (OrderBy only set from hardcoded literals by all callers), inbox.go:755 (internally-built query templates), backend_controlplane_breakdowns.go:198 (whitelisted whereClause with parameterized args). |
| `go:S4790` | `internal/apiserver/mcp_schema.go:78`, `internal/docsearch/search.go:234` | **Safe** | Non-cryptographic use: sha1 truncates module names to fit 64-char MCP limit; md5 is a deterministic simhash for word-level text search. Neither is password/credential-related. |
| `go:S5443` | `internal/repl/repl.go:226` | **Safe** | Primary history path is `~/.ailang_history`; `os.TempDir()` is a defensive fallback only when `os.UserHomeDir()` fails. |
| `Web:S5725` | `internal/server/dist/index.html:10` | **Safe** | Google Fonts stylesheet from trusted CDN in generated UI bundle; SRI would require re-hashing on every Google Fonts API change; bundle is served only on localhost from the single-tenant Collaboration Hub daemon. |

## Issues — per-issue via `mark_fp.sh ISSUE_KEY "comment"`

| Rule | File:line | Verdict | Comment |
|------|-----------|---------|---------|
| `gosecurity:S6096` | `internal/builtins/tar.go:472,476,484` | **False Positive** | Guarded by isEntryPathTraversal + filepath.Rel containment check at lines 458-468; analyzer doesn't follow the guard. |
| `gosecurity:S6096` | `internal/pkg/tarball.go` (~L152-177, sink ~L167) | **Fixed + False Positive** | `ExtractTarball` (the `ailang install` extract path) was hardened 2026-07-14 to match `builtins/tar.go`: `isTarPathTraversal` + `filepath.Rel` containment (L152-163) + explicit symlink/hardlink rejection (L174-177). The fix did **not** auto-resolve the finding — Sonar's taint engine doesn't model `filepath.Rel` as a sanitizer, so it re-raised on the FS sink (same as the sibling row above). Correct disposition is **mark FP**. |
| `go:S5542` | `internal/builtins/crypto_rsa.go:89,238` | **False Positive** | PKCS1v15 used for signature verification only (required for RS256 JWT/JWK interop), not encryption. |
| `go:S5542` | `internal/executor/ghapp.go:188` | **False Positive** | PKCS1v15 used for RS256 JWT signature generation required by GitHub App authentication, not encryption. |
| `gosecurity:S2083` | `internal/apiserver/docs_tools_smoke_test.go:80` | **Fixed + False Positive** | Test-only localhost httptest server (`fakeRepo` in `*_test.go`); hardened in commit `172785531` to use `http.ServeFileFS(w, r, os.DirFS(root), rel)` with explicit `..` rejection. Sonar taint analysis does not model `os.DirFS` as a sanitizer. |
| `gosecurity:S6350` | `internal/coordinator/daemon_github.go:119` | **Fixed + False Positive** | Hardened in commit `172785531` + `messaging.ValidateInputRepo`: `repo.Repo` strictly matches `^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`, leading `-` is rejected for repo and inbox, and all flags use `--flag=value` with `exec.CommandContext` (no shell). Sonar taint engine does not model `ValidateInputRepo` as a sanitizer. |
| `text:S8564` | `internal/apiserver/templates/web_app/ui/package.json` | **False Positive** | Code generation template — not an installed package; lock file is irrelevant; users run npm install after copying the template. |
| `text:S8564` | `cmd/ailang/editor_assets/vscode/package.json` | **False Positive** | Embedded VS Code extension asset (syntax highlighting only, no runtime deps installed from CI); lock file is not applicable for embedded editor assets. |

## Issues — bulk via `mark_wontfix.sh RULE_KEY "comment"`

Use `mark_wontfix.sh` when an entire rule's findings are not product concerns in
our context (as opposed to `mark_fp.sh` for per-issue analyzer false positives).

| Rule | Scope | Verdict | Comment |
|------|-------|---------|---------|
| `go:S3776` | all Go sources | **Won't Fix** | Cognitive Complexity threshold (15) is calibrated for CRUD apps. Lexer, parser, type-checker, and VM builtins inherently have high branching — refactoring would reduce readability without improving correctness. |
| `typescript:S1082` | `ui/.../EvolutionTree*.tsx` (a11y — clickable without keyboard listener) | **Won't Fix** | EvolutionTree visualization component; a11y keyboard-listener parity is not a product requirement for this internal observability view. |
| `typescript:S3923` | `ui/.../EvolutionTree.tsx` (duplicate branches) | **Won't Fix** | Duplicate branches in EvolutionTree render logic are intentional for readability; refactor deferred to a dedicated UI rework sprint. |

## Workflow note

For hotspots: `mark_safe.sh` paginates the first 500 TO_REVIEW hotspots and filters
client-side by rule, so if a rule has >500 pending hotspots rerun the script until
its count reaches zero.

For issues: `fetch_issues.sh` prints the issue key in the last column. Pass that
key to `mark_fp.sh`. The comment is added first (for audit trail), then the
transition is applied.

For bulk Won't Fix: `mark_wontfix.sh RULE_KEY "comment"` transitions every open
issue matching the rule in a single run — same pagination caveat as `mark_safe.sh`.
| `go:S6418` | `internal/eval_harness/httpmock.go:19` (key AZ6XLcWep2VFTZekZ1ui) | **FP** | MockHTTPURLToken is the template placeholder string "{{MOCK_HTTP_URL}}", substituted with a local mock-server URL at runtime — not a credential. |
| `go:S5443` | `internal/executor/motoko/{motoko.go:405,isolation.go:54}` (keys AZ4IVJt6y_bEga48CWqB, AZ4IVJvty_bEga48CWqD) | **FP** | Per-session temp paths on the single-tenant eval rig (same rationale as go:S5445 worktree decision); deterministic names are deliberate for per-session debugging/cleanup. |
| `go:S4036` | `internal/executor/motoko/motoko.go:{655,665}` vuln-typed pair (keys AZ8T7J0blyXstVJKHcIT, AZ8T7J0blyXstVJKHcIU) — scope EXTENDED 2026-07-12 to internal/coordinator/, cmd/registry-validator/, internal/auth/gcp/, internal/executor/; EXTENDED 2026-07-21 to internal/eval_harness/ — pending keys (no SONAR_PAT in agent session): AZ9_V1aF2v84aGN84oqR/S/T (motoko/healthcheck.go:99,140,150), AZ9tWkujLG18L6h5L1Ry/z (gemini_evaluator_bridge.go:378,747). process_unix.go:35 was instead FIXED in code (fixed /bin/ps path, no PATH lookup) | **FP / Safe** | Running known system/dev tools (lsof, ps, git, gcloud, ailang) from PATH is standard for the single-tenant developer CLI, daemon, and rig executors. |
