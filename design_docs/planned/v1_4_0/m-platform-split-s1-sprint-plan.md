# Sprint Plan: `M-PLATFORM-SPLIT-S1` (M0 + M1 + M2)

**Sprint ID:** `M-PLATFORM-SPLIT-S1`  
**Design Doc:** [m-platform-split.md](../v1_1_0/m-platform-split.md) (D1–D4 approved; quorum run)  
**Governing ADR:** [ADR-003](../../decisions/ADR-003-open-core-repository-boundary.md)  
**Base Commit:** `v1.3.0` / `origin/dev` (`117078f3a`)  
**Target Release:** `v1.4.0`  
**Status:** Completed (2026-12-21) — M0, M1a, M1b, M1c, and M2 landed and verified; Sprint 2 (M3 quiet-window move + M4 two-binary split) is now unblocked.

---

## Scope & Risk Boundary

This sprint executes **M0 (Instrumentation) + M1 (Seams S1–S9) + M2 (`-tags ailang_lang` + CI gate)**.

- **Zero default-binary / deploy impact:** Default `go build ./cmd/ailang`, `docs/docs/reference/cli.md`, Cloud Run Dockerfiles, and Terraform stay byte-identical throughout Sprint 1.
- **Zero mass-move merge-conflict risk:** **M3** (`git mv` of 1,428 `.go` files / 1,055 import lines into `internal/ops/`) and **M4** (two-binary release split `ailang` + `ailang-ops`) are explicitly deferred to **Sprint 2** once Sprint 1 is green and mission loops are paused for a quiet window.
- **Preconditions verified on `v1.3.0` (`117078f3a`):**
  - Dashboard UI (`ui/`, `internal/server/dist`) is **already removed**.
  - `scripts/check_boundaries.sh` passes with 0 violations.
  - All 5 live drifts since `2026-11-12` (`ai_routes.go`, `runner/handlers_embed.go`, `pkg_checkpoint.go`, `pkg_quality.go`, `internal/pkg/hasher_v2_reexport_test.go`, `messages.go`) are folded directly into M0 and seams S2/S6/S8 below.

---

## Milestones

### M0 — Instrumentation (`tools/simplicity_metrics.sh`)
**Est.:** ~0.5 day · **Risk:** None (metrics script only)

- Add `INTERNAL_TIER_PKGS` (45 `T` prefixes), `MESSAGE_PLANE_PKGS` (5 `X` prefixes per D2=b), and `CMD_I` file regex (including `messages\.go|messages_` per D2=b) to `tools/simplicity_metrics.sh` alongside `PLATFORM_PKGS`.
- Compute and report four new metrics in JSON and table output:
  - `internal_tier_loc`
  - `message_plane_loc`
  - `lang_to_internal_edges` (package-level `L → T/X`, baseline `5`)
  - `lang_cmd_files_importing_internal` (public/shared `cmd/ailang` files importing `T/X`, baseline `8` after D2=b)
- **Acceptance criteria:**
  - `tools/simplicity_metrics.sh --no-test --offline` exits `0` and prints the four new rows matching the `v1.3.0` baseline (`5` package edges, `8` cmd files).
  - Bash 3.2 compatible (`bash -n tools/simplicity_metrics.sh`).

### M1a — Leaf & Startup Seams (S1, S3, S4, S5, S9)
**Est.:** ~1.5 days · **Risk:** Low (5 small, independent, revertible commits)

- **S1 (`commands.go → observatory`):** Add `cmd/ailang/ops_init.go` registering `probeObservatoryHealth = func() { observatory.CheckHealth(observatory.DefaultDatabasePath()) }`; default value in `cmd/ailang/commands.go` is `nil` (guarded before call; language-only build has no platform commands).
- **S3 (`prompt_freeze_core.go → eval_harness`):** Move `FrozenMarker` and `IsHexSHA256` from `internal/eval_harness` down to `internal/prompt` (keeping type/func re-exports in `internal/eval_harness`). Update `cmd/ailang/prompt_freeze_core.go`.
- **S4 (`run_policy_supervise.go → executor`):** Move `PolicyCredentialVars` down to `internal/policy` (keeping re-export in `internal/executor`). Update `cmd/ailang/run_policy_supervise.go`.
- **S5 + S9a (`internal/ai/{openai,ollama} → riglock` + test edge):** Move `internal/riglock/lease_transport.go` (`WithLease`, `LeaseHeader`, 58 lines, stdlib + `internal/config` only) and its unit tests down to new leaf `internal/riglease` (keeping re-exports in `internal/riglock`). Update `internal/ai/ollama/client.go`, `internal/ai/openai/client.go`, and `internal/ai/openai/rig_lease_test.go`. Zero behavior change in either build.
- **S9b (`internal/proctree` tests → `internal/executor/*`):** Move `internal/proctree/adapters_unix_test.go` (which exercises real `claude`/`codex`/`pi` executors) to `internal/executor/proctree_integration_test.go`; keep fake-child unit tests in `internal/proctree`.
- **Acceptance criteria:** `go test ./internal/prompt/... ./internal/policy/... ./internal/riglease/... ./internal/riglock/... ./internal/ai/... ./internal/proctree/... ./internal/executor/... ./cmd/ailang/...` green; `lang_to_internal_edges` drops `5 → 3`; test-only `L → T/X` packages drop `3 → 1`.

### M1b — Model Registry & Embedder Seams (S2, S6)
**Est.:** ~1.5 days · **Risk:** Low (move-down refactors with re-exports)

- **S2 (`cmd/ailang/{ai_handlers,ai_prepare,ai_routes}.go → eval_harness`):** Move `ModelConfig`, `InitModelsConfig`, and `ResolveModelName` (and supporting YAML/embedded config types) into `internal/modelreg` (re-exporting aliases/wrappers in `internal/eval_harness` for ops callers). Update `ai_handlers.go`, `ai_prepare.go`, `ai_routes.go`.
- **S6 (`internal/docsearch` + `internal/runner/handlers_embed.go → messaging`):** Move `EmbedConfig`, `OllamaEmbedConfig`, `LoadEmbedConfigFromEnv`, `NewOllamaEmbedder`, `LoadRuntimeEmbedConfig`, `NewRuntimeEmbedder` from `internal/messaging` down to leaf `internal/embedder` (re-exporting in `internal/messaging`). Update `internal/docsearch/embed.go` and `internal/runner/handlers_embed.go`.
- **Acceptance criteria:** `go test ./internal/modelreg/... ./internal/eval_harness/... ./internal/embedder/... ./internal/docsearch/... ./internal/runner/... ./internal/messaging/... ./cmd/ailang/...` green; `lang_to_internal_edges` drops `3 → 1`.

### M1c — Feedback Hook & Package Messaging Seams (S7, S8)
**Est.:** ~1.5 days · **Risk:** Low–Medium (registration hooks with explicit stderr notices)

- **S7 (`internal/apiserver → feedback`):** Introduce `apiserver.RegisterFeedbackTool(handler)` (called from `cmd/ailang/ops_init.go` in default build). In language-only build (when unregistered), `serve-api` prints one explicit stderr line at startup that `submit_feedback` is not registered (no silent drop). Update `internal/apiserver/feedback_tool.go` + tool-list tests (registered vs unregistered).
- **S8 (`cmd/ailang/pkg_{publish,msg,commands,checkpoint,quality}.go` + `internal/pkg/hasher_v2_reexport_test.go → messaging/pubsub`):**
  - Move pure envelope, inbox-address, and version-classification types (`PackageVersionInfo`, `FormatPackageInbox`, `FormatWorkspaceInbox`, `ParseInboxAddress`, `PackageMessageEnvelope`, `PackageMessageSchema`, `PkgMsgUpgradeAvailable`, `PackageRef`, `ValidatePackageMessage`, `ClassifyVersionChange`, `CanonicalSignatures`) from `internal/messaging` to leaf `internal/pkgmsg` (re-exporting in `internal/messaging`).
  - Extract `pkg` message store / publish-notification / cascade-publisher operations behind registration hooks wired by `cmd/ailang/ops_init.go`. When hooks are absent (language-only build), `pkg publish` prints one explicit stderr line that registry notifications were not sent (no silent drop), and `pkg msg` / inbox-poll helpers return a named ops-required error.
  - Update `internal/pkg/hasher_v2_reexport_test.go` to import `internal/pkgmsg` (and verify `internal/pkg/authority_boundary_test.go`).
- **Acceptance criteria:**
  - `lang_to_internal_edges`: **`5 → 0`**
  - Test-only `L → T/X` edges: **`6 → 0`**
  - `lang_cmd_files_importing_internal`: **`8 → 0`**
  - `make test` and `make check-boundaries` green.

### M2 — Build Tag `-tags ailang_lang`, Closure Gate & CI Job
**Est.:** ~2 days · **Risk:** Low (default build unchanged)

- Add `//go:build !ailang_lang` to all Internal-tier `cmd/ailang` files (including `messages.go` + `messages_*.go` per D2=b, and `ops_init.go`), separating Internal command table rows from `commands_platform.go`/`commands_eval.go` into tagged files.
- Add `cmd/ailang/ops_absent.go` (`//go:build ailang_lang`) returning a clear one-line message (`ailang <cmd>: not in this build (ailang-ops)`) and exit code `2` for tagged-out commands.
- Add `TestLanguageBinaryIsALeaf` in `internal/diag/closure_test.go`:
  - `go list -deps -tags ailang_lang ./cmd/ailang` reaches **0** `T` or `X` packages.
  - `go list -test -deps` over every `L` package reaches **0** `T` or `X` packages.
- Add CI job `build-lang-only` in `.github/workflows/ci.yml` that builds `go build -tags ailang_lang ./cmd/ailang` and exercises `run`, `check`, `test`, `pkg lock`, `fmt --check` on `examples/`.
- **Acceptance criteria:**
  1. `make check-cli-docs` passes with `docs/docs/reference/cli.md` byte-identical on default build.
  2. `TestLanguageBinaryIsALeaf` passes (0 `T`/`X` imports from tagged binary and from `L` tests).
  3. Third-party Go modules linked by `go build -tags ailang_lang ./cmd/ailang` **≤ 45** (down from 91).
  4. Tagged binary size recorded beside default binary size in sprint completion notes.

---

## Out of Scope for Sprint 1 (Queued for Sprint 2)
- **M3:** `git mv` of 45 `T` + 5 `X` packages (~1,428 `.go` files) into `internal/ops/` and 210 command files into `internal/ops/cli` (requires quiet window with mission loops paused).
- **M4:** Two-binary release split (`cmd/ailang` with `-tags ailang_lang` + delegation shim; `cmd/ailang-ops`; Cloud Run Dockerfiles).
- **Phase 3 (ADR-003):** Extracting `internal/ops/` into private `sunholo-data/ailang-ops`.

---

## Measured Completion Results (2026-12-21)

| Metric | Before (v1.3.0) | After Sprint 1 (M2) |
|---|---:|---:|
| `lang_to_internal_edges` (package `L → T/X`) | 5 | **0** |
| Test-only `L → T/X` edges | 6 (3 pkgs) | **0** |
| `lang_cmd_files_importing_internal` (outside `CMD_INTERNAL_RE`) | 11 | **0** |
| `T`/`X` packages in `-tags ailang_lang ./cmd/ailang` | n/a | **0** (`TestLanguageBinaryIsALeaf` green) |
| Third-party Go modules linked (`default` vs `-tags ailang_lang`) | 91 | **68** (-23; remaining OTel/gRPC/SQLite/WS come from `internal/platform/*`, explicitly out of scope per §10) |
| Binary size (`darwin/arm64`) | 115.9 MB (`115,897,698` B) | **67.2 MB** (`67,159,586` B, **-42%**) |
| Default build `docs/docs/reference/cli.md` | baseline | **Byte-identical** (`make check-cli-docs` green) |
