# M-PLATFORM-SPLIT Phase 3: Cross-Repository Extraction of `sunholo-data/ailang-ops`

**Status**: Implemented (2026-12-24)
**Target**: v1.6.0
**Priority**: P1 (High — completes ADR-003 Open-Core boundary)
**Estimated**: 5–7 days across 3 reversible stages (3A: 3–4d, 3B: 1–2d, 3C: 1d)
**Dependencies**: [ADR-003](../../decisions/ADR-003-open-core-repository-boundary.md), [M-PLATFORM-SPLIT M0–M4 + M3b](../v1_1_0/m-platform-split.md) (shipped in v1.4.0), PR #2911 (legacy `launchd` mission runner retirement)
**Measured on**: `origin/dev` @ `443bb8f83` (post-v1.5.0 + PR #2911)
**Owner**: Mark Edmondson / Holosun ApS

---

## 1. Problem Statement

Phases 0–2 of [ADR-003](../../decisions/ADR-003-open-core-repository-boundary.md) (`v1.4.0`–`v1.4.1`, plus legacy mission retirement in PR `#2911`) established the license boundary (`NOTICE` + cleaned `LICENSE`), split the shipped binaries (`ailang` 64 MB language-only vs. `ailang-ops` 111 MB), and isolated all operational packages under `internal/ops/`.

However, **all 184,302 prod LOC** of `internal/ops/` still physically live in the public `sunholo-data/ailang` repository:

- **Forward-only commercial boundary still incomplete:** Cloud control plane (`coordinator`, `observatory`, `server`, `storage/firestore`, `pubsub`, `dispatch`), hosted execution gateways (`claudegateway`, `creditbudget`, `accessapproval`, `credentiallease`, `executor_oauth/`), Cloud Build configs (`docker/`, `deploy/`, `cloudbuild-*.yaml`), and proprietary fine-tuning pipelines (`tools/finetune/`) still receive ongoing commits in public `sunholo-data/ailang`. *(Per ADR-003, code already in public git history stays Apache-2.0 at historical commits — no history rewriting; the goal is forward-only separation of new and ongoing commercial development.)*
- **Root `go.mod` still carries 23 ops-only third-party modules** (`cloud.google.com/go/{firestore,pubsub,run,secretmanager,storage}`, `firebase.google.com/go/v4`, Envoy/SPIFFE/JWT, etc.; V13) out of 99 `require` lines that are never linked into the `ailang` binary (`-tags ailang_lang`), creating Dependabot/CVE noise and bloated transitive graphs for external Go embedders. Nested `internal/ops/go.mod` (M5) was intentionally deferred in [m-platform-split-m5-nested-module.md](../v1_4_0/m-platform-split-m5-nested-module.md) (M5 D5) because cross-repo extraction removes those 23 modules with zero `go.work` tax.
- **Go compiler visibility blocker:** An external module (`github.com/sunholo-data/ailang-ops`) cannot import `github.com/sunholo-data/ailang/internal/...`. Today `internal/ops/...` directly imports **44** non-ops `internal/*` packages across all OSes (`40` prod + `4` test-only; V3, V20), plus relocating `eval_*`/`browser` out of `internal/ops/` creates **4** additional edges from ops CLI & `quorum` (`eval_harness`, `eval_analysis`, `eval_analyzer`, `browser`; V25).
- **Superset CLI coupling:** Today `ailang-ops` is built from `./cmd/ailang` (embedding all language commands + ops commands), tying its entry point to `cmd/ailang` internals.

**Impact:** Until Phase 3 lands, new cloud/ops code is split awkwardly across repos, public `ailang` carries **~131.4k prod LOC** of private cloud/fleet ops code + 23 GCP/Firebase modules, and Cloud Build builds all Cloud Run services from the public language repository.

---

## 2. Goals

**Primary Goal:** Extract the private cloud/fleet/ops platform into `sunholo-data/ailang-ops` as a standalone ops-only binary consuming public `github.com/sunholo-data/ailang` via a narrow, stable `pkg/` API — with **zero production downtime** and **zero broken public benchmark workflows**.

**Success Metrics:**
- Direct imports from `cmd/ailang-ops/...` and `internal/ops/...` across `Imports`, `TestImports`, and `XTestImports` (`GOOS={linux,darwin,windows}`) into `github.com/sunholo-data/ailang/internal/...` (outside `internal/ops/...`): **44 existing (40 prod + 4 test-only) + 4 created by the `evalsuite` move = 48 → 0**, enforced by CI gate `TestOpsHasZeroInternalImports` plus a temporary-module `GOWORK=off` build check before extraction.
- Public `sunholo-data/ailang` Go code extracted to private `sunholo-data/ailang-ops`: **~131.4k prod LOC / ~92k test LOC** (77.8k non-CLI ops tests + ~14k ops CLI tests; V2, V26) + `docker/`, `deploy/`, `executor_oauth/`, `tools/finetune/`, `cloudbuild-*.yaml`.
- Root `sunholo-data/ailang/go.mod` `require` count: **99 → ≤76 (-23 ops-only GCP/Firebase/Envoy modules)** with **0** `go.work` files in the public repo (verified in V13 that keeping evals + `executor` + `microrag` + promoted `pkg/*` public reintroduces **0** of the 23 modules).
- Public benchmark & local agent-harness suite (**28.5k prod LOC** `internal/evalsuite/*` behind narrow `pkg/evalsuite` facade + **16.5k prod LOC** `pkg/executor` + standalone `cmd/ailang-eval`) and local brain tool (`internal/microrag` + `cmd/ailang-microrag-mcp`) remain **100% runnable** from `sunholo-data/ailang` with zero dependency on private `ailang-ops`, while the shipped `ailang` binary (`-tags ailang_lang`) remains ≤64 MB.
- Cloud Run services (`dashboard`, `mcp` with `submit_feedback`, `coordinator`, `executor-mcp`, `agent-motoko`, `registry-validator`) verified green on `ailang-multivac-dev` from `ailang-ops` images **before** switching prod or pruning `ailang`.

---

## 3. High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| **D1: Keep eval & local agent-harness suite public in `ailang`** (`internal/evalsuite/{harness,analysis,analyzer,browser}` behind narrow `pkg/evalsuite` facade + `pkg/executor`) | Matches ADR-003 Bucket 2 (reproducible public benchmarks), avoids two-repo churn on every language/prompt PR, and avoids exposing `internal/prompt` & `internal/stdlibroot` as public Go APIs. Keeping `executor` public (`pkg/executor`) and exposing a narrow `pkg/evalsuite` facade lets private `ailang-ops` (`coordinator`, `observatory`, fleet eval CLI) import them legally under Go's visibility rules (V6, V9, V25). Uses unused root `internal/evalsuite/` — never `internal/eval/` which is the existing language evaluator (V19). | **human (Mark, 2026-12-23 — Locked)** | design | high |
| **D2: `ailang-ops` is a standalone ops-only binary (`cmd/ailang-ops`)** | Eliminates exporting `cmd/ailang` as a public `pkg/langcli` API. `ailang-ops` owns ops/cloud commands and delegates language commands to `ailang` (mirroring `cmd/ailang/ops_absent.go`; V15), guarded against both self-exec (`isSameExecutable`) AND cross-binary ping-pong loops (`AILANG_DELEGATED_FROM` env guard; §5.3). Docker images install both binaries (`/usr/local/bin/ailang` + `/usr/local/bin/ailang-ops`). | **human (Mark, 2026-12-23 — Locked)** | design | high |
| **D3: Curated public Go API under `pkg/`** (19 packages: 14 prod + `pkg/ai/openai` + narrow `pkg/evalsuite` facade + 3 cross-process state contracts `pkg/statedir`, `pkg/sqliteopen`, `pkg/simhash`, plus `pkg/executor`; §5.2 rows 4, 7, 8) | Go forbids cross-repo imports of `internal/*`, and shared on-disk state (`~/.ailang/state/`, SQLite pragmas, persisted SimHash fingerprints) MUST have one single implementation across `ailang` and `ailang-ops` to prevent silent cross-binary drift (V27). All 19 + `pkg/executor` are verified to introduce **0** of the 23 ops-only Go modules into `go.mod` (V13). | **human (ratify exact 19-pkg + `pkg/executor` list in Design Freeze)** | design | med |
| **D4: Split `internal/config` (3,287 prod LOC, 19 ops importers; V17) into language config vs. `internal/ops/opsconfig`** | Removes cloud/coordinator/observatory env vars from `ailang` and breaks the single widest coupling edge (19 packages). Shared env-var names/defaults read by both binaries (`AILANG_STATE_DIR`, OTel endpoint keys) live in `pkg/statedir` / shared constants (V27). Requires adding `internal/ops/opsconfig/` to `.golangci.yml` `forbidigo` exemptions (V16). | agent | Stage 3A | med |
| **D5: Replace Google Buildpacks (`pack`) with `docker/Dockerfile.coordinator`** | `cloudbuild-{dev,release}.yaml` currently build `coordinator` via `gcr.io/k8s-skaffold/pack` with `GOOGLE_BUILDABLE=./cmd/ailang/` (V18). Replacing with an explicit `Dockerfile.coordinator` building `./cmd/ailang-ops` matches `Dockerfile.dashboard` and `Dockerfile.mcp` and ensures both `ailang` and `ailang-ops` binaries are present in the container. | agent | Stage 3B | low |
| **D6: Keep `ailang-world` public Apache-2.0 + `NOTICE`** | Required for Kaggle PLE open-source prize compliance (ADR-003 Option W1). Hosted/enterprise World Cloud extensions go directly in private `ailang-ops`. | **human (Mark, 2026-12-21 — Locked)** | design | high |
| **D7: Ship standalone public eval CLI in `cmd/ailang-eval` while `ailang` release stays `-tags ailang_lang` (≤64 MB) and fleet-coupled eval commands live in `ailang-ops`** | Keeps shipped `ailang` at 64 MB (zero eval/browser/executor bloat). `cmd/ailang-eval` (`make build-eval`) runs standalone local eval commands with zero `internal/ops/` imports, while fleet-coupled commands (`eval-chains`, `eval-observatory`, `eval-suite --observatory/--riglock`) live in `ailang-ops` calling `pkg/evalsuite` + `pkg/executor` (V21, V25). `TestLanguageBinaryIsALeaf` guards `internal/ops/...`, `internal/evalsuite/...`, `pkg/evalsuite/...`, and `pkg/executor/...` while explicitly allowing `internal/eval` (V19). | **human (ratify in Design Freeze)** | Stage 3A entry | med |
| **D8: Decouple `eval_analysis` from `observatory` via `pkg/evalsuite.ChainSummaryReader` interface** | Resolves V7's 2-file reverse edge (`headline_kpi.go`, `loader_chains.go`) unconditionally: `pkg/evalsuite` exports the read-only `ChainSummaryReader` interface (local JSON/SQLite implementation in `internal/evalsuite/analysis`; Observatory implementation wired in `ailang-ops`). | agent | Stage 3A | low |
| **D9: Keep `internal/microrag` (`ailang brain` / `cmd/ailang-microrag-mcp`) public in `ailang`** | `cmd/ailang-microrag-mcp/main.go:27` is already a public binary in `cmd/`, `microrag` has 0 imports of other `internal/ops/*` packages, and `cli/microrag.go` is purely local Brain indexing (`effects.BrainStore`, `prompt`, `builtins`, `platform/sharedmem`; V24). Keeping it public preserves `cmd/ailang-microrag-mcp` and eliminates 4 cross-boundary edges cleanly. | agent | Stage 3A | low |

### Design Freeze (Hard Entry Gate for Stage 3A)

All entry criteria ratified (Mark, 2026-12-23):
- [x] **D1 locked:** Evals + `executor` stay public in `sunholo-data/ailang` (`internal/evalsuite/` + `pkg/evalsuite` + `pkg/executor`) (Mark, 2026-12-23).
- [x] **D2 locked:** `ailang-ops` becomes standalone ops-only binary (Mark, 2026-12-23).
- [x] **D3 ratified:** Exact 19-package `pkg/` promotion list + `pkg/executor` (§5.2 rows 4, 7, 8) approved (Mark, 2026-12-23).
- [x] **D7 ratified:** `cmd/ailang-eval` (`make build-eval`) for standalone public evals while `ailang` stays `-tags ailang_lang` and fleet-wired eval commands live in `ailang-ops` (Mark, 2026-12-23).
- [x] **`v1.5.0` released:** Confirmed shipped (2026-12-23); targeting `v1.6.0`.

---

## 4. Verification Log

Every premise, count, symbol usage, and negative-existence claim in this doc was verified directly against `origin/dev` @ `443bb8f83` (2026-12-23):

| ID | Claim | Method / Command | Verified Result |
|---|---|---|---|
| V1 | `sunholo-data/ailang-ops` exists as a private landing-zone repo with no Go code yet | `gh api repos/sunholo-data/ailang-ops/contents --jq '.[].path'` | Confirmed: `.gitignore`, `AGENTS.md`, `CLAUDE.md`, `LICENSE`, `README.md`, `docs/` only. |
| V2 | `internal/ops/` totals **184,302 prod LOC** (+ 143,977 test LOC) across 33 subpackages after PR #2911 | Python LOC walk over `internal/ops/` on `443bb8f83` | Confirmed (`cli` 45,186, `coordinator` 32,844, `observatory` 18,087, `executor` 16,537, `eval_harness` 13,344, `eval_analysis` 8,909, `storage` 8,839, `messaging` 8,203, `server` 5,810, `browser` 4,860, `quota` 3,176, `quorum` 2,345, `microrag` 1,406, `eval_analyzer` 1,352, + 19 smaller pkgs = 184,302 prod LOC). |
| V3 | `internal/ops/...` directly imports exactly **40** non-ops `internal/*` packages in prod code | `go list -f '{{.ImportPath}}\|{{range .Imports}}{{.}},{{end}}' ./internal/ops/...` on `443bb8f83` | Confirmed: all 40 prod packages reconciled 1:1 in §5.2 (`5 + 4 + 1 + 14 + 13 + 3 = 40`). |
| V4 | `internal/ops/astedit` (156 prod LOC) is the sole non-CLI ops package importing `internal/{ast,lexer,parser}` | Import matrix on `443bb8f83` | Confirmed: `ast` (1: `astedit`), `lexer` (1: `astedit`), `parser` (1: `astedit`). |
| V5 | `internal/mapval` (101 prod LOC) has zero callers outside `internal/ops/storage/firestore` | `comm -23` of `internal/ops` imports vs. `go list -tags ailang_lang -deps ./cmd/ailang` + `grep -rl 'internal/mapval' internal/ops` | Confirmed: 18 prod files, all inside `internal/ops/storage/firestore/`. |
| V6 | `eval_harness` deeply imports `executor` (19 prod files), while `executor` imports only ONE ops package (`riglock`, 3 sites) | `go list` + `grep -rn 'internal/ops/' internal/ops/eval_harness/ internal/ops/executor/` | Confirmed: `executor/{motoko,pi,opencode}` → `riglock` only. |
| V7 | `eval_analysis` imports only ONE private ops package (`observatory`, 2 prod files) | `grep -rn 'internal/ops/observatory' internal/ops/eval_analysis/` | Confirmed: `headline_kpi.go:19` and `loader_chains.go:10`. |
| V8 | `eval_harness` imports `internal/ops/policy` in only 1 prod file (`harm_class.go`) | `grep -rn 'internal/ops/policy' internal/ops/eval_harness/` | Confirmed: `internal/ops/eval_harness/harm_class.go` (plus `_test.go`). |
| V9 | Non-CLI, non-quorum private ops packages import ZERO `eval_*`/`browser`/`astedit` packages, and import `executor` from only `coordinator` and `observatory` | Filtered import matrix on `443bb8f83` + V25 | Confirmed: `quorum/{call,run}.go` uses only `eval_harness.ModelConfig`/`InitModelsConfig` (switches to `pkg/modelreg`); fleet eval CLI files use `pkg/evalsuite` (V25). |
| V10 | Language-only binary (`-tags ailang_lang ./cmd/ailang`) currently links 0 `internal/ops/*` packages | `go test ./internal/diag -run TestLanguageBinaryIsALeaf` on `443bb8f83` | Confirmed: PASS. |
| V11 | Hosted MCP (`mcp.ailang.sunholo.com`) requires `submit_feedback` via `ailang-ops serve-api` (per [m-platform-split.md](../v1_1_0/m-platform-split.md) Decision D6) | Verified live on prod `v1.4.1` + `grep -rl 'internal/apiserver' internal/ops` | Confirmed: only 2 prod files (`cli/ops_init.go`, `cli/register.go`) import `internal/apiserver` to register the feedback hook. |
| V12 | No `internal/ops/go.mod` or `go.work` exists on `origin/dev` (negative existence check; per [m-platform-split-m5-nested-module.md](../v1_4_0/m-platform-split-m5-nested-module.md) Decision D5) | `ls internal/ops/go.mod go.work` | Confirmed: neither file exists. |
| V13 | Root `go.mod` has **99** `require` lines; **23** third-party modules are ops-only (`91` full vs `68` lang-only), and keeping `eval_*` + `browser` + `executor` + `microrag` + all promoted `pkg/*` packages public reintroduces **0** of those 23 modules | `grep -cE '^\s+[a-z].* v[0-9]' go.mod` (=99) + `go list -deps` diff across `./cmd/ailang`, `-tags ailang_lang ./cmd/ailang`, and the full public package set (`eval_*`, `browser`, `executor`, `microrag`, promoted `pkg/*`) | Confirmed: `full_mods=91`, `lang_mods=68`, `ops_only_vs_lang=23`, `ops_only_vs_pub=23`, `reintroduced_by_pub=[]` (`microrag` imports only `config`/`statedir`/`telemetry`/OTel/yaml, all already in `lang_mods`). Target `99 → ≤76` is exact. |
| V14 | `internal/embedder` (1,339 prod LOC) HAS language-side callers (cannot move to ops-only) | `grep -rn '"github.com/sunholo-data/ailang/internal/embedder"' internal/ cmd/ tools/` | Confirmed: imported by `internal/runner/handlers_embed.go:6` and `internal/docsearch/embed.go:15` in addition to `internal/ops/messaging/embedder.go:3`. Promoted to `pkg/embedder` (§5.2 row 4). |
| V15 | `isSameExecutable` and `delegateOrExit` already exist for `ailang → ailang-ops` exec delegation and fail loud with exit code 2 when missing | `sed -n '84,155p' cmd/ailang/ops_absent.go` | Confirmed: `isSameExecutable` at `cmd/ailang/ops_absent.go:84`; `delegateOrExit` at `cmd/ailang/ops_absent.go:137` prints error to stderr and exits `2`. Bidirectional loop protection added via `AILANG_DELEGATED_FROM` (§5.3). |
| V16 | `.golangci.yml` enforces `forbidigo` on `os.Getenv`/`os.LookupEnv` with explicit path exemptions for `internal/config/`, `internal/statedir/`, `internal/testutil/`, and `_test.go` | `sed -n '55,75p' .golangci.yml` | Confirmed: `internal/ops/opsconfig/` and `internal/ops/opskit/statedir/` must be added to `.golangci.yml` (and to `ailang-ops/.golangci.yml`) in Stage 3A-3. |
| V17 | `internal/config` is **3,287 prod LOC** (4,419 total with tests) imported by **19** `internal/ops/*` subpackages | Python LOC count + V3 import matrix on `443bb8f83` | Confirmed: 3,287 prod LOC; 19 direct ops subpackage importers. |
| V18 | Cloud Build currently builds `coordinator` with Google Buildpacks targeting `./cmd/ailang/` | `grep -n 'GOOGLE_BUILDABLE\|k8s-skaffold/pack' cloudbuild-dev.yaml cloudbuild-release.yaml` | Confirmed: `cloudbuild-dev.yaml:92,100` and `cloudbuild-release.yaml:112,120`. |
| V19 | Destination `internal/evalsuite/` does not exist (free namespace), whereas `internal/eval` IS the existing language evaluator linked into `-tags ailang_lang` | `os.path.exists("internal/evalsuite")` + `go list -tags ailang_lang -deps ./cmd/ailang \| grep '/internal/eval'` on `443bb8f83` | Confirmed: `internal/evalsuite` absent (`False`); language binary links `github.com/sunholo-data/ailang/internal/eval`. |
| V20 | Full cross-GOOS (`linux`, `darwin`, `windows`) `Imports` + `TestImports` + `XTestImports` of `./internal/ops/...` yields **44** total non-ops `internal/*` packages: **40 prod** + **4 test-only** (`ai/openai`, `iface`, `platform/sharedmem`, `testutil`) | Cross-GOOS `go list` script on `443bb8f83` | Confirmed: 40 prod (identical across all 3 OSes) + 4 test-only (`iface`: `messaging/contracts_marker_test.go:6`; `platform/sharedmem`: `cli/microrag_test.go:10`; `ai/openai`: `eval_harness`; `testutil`: 28 ops test files). |
| V21 | Exact non-eval `internal/ops/*` imports in `internal/ops/cli/eval*.go` & `browser*.go` (34 prod files) | Python regex import scan over `internal/ops/cli/{eval,browser}*.go` on `443bb8f83` | Confirmed: `observatory` (9 files), `messaging` (4 files), `riglock` (2 files), `claudehistory` (1 file). Drives D7's split between standalone `cmd/ailang-eval` and fleet-wired ops eval commands. |
| V22 | Dependency check on row-5 utilities: 9 of 11 have **0** `internal/*` dependencies; `telemetry` and `platform/otel` pull in `internal/effects` | `go list -deps ./internal/<pkg>` for all 11 helpers on `443bb8f83` | Confirmed: `statedir`, `strutil`, `simhash`, `sqliteopen`, `proctree`, `gitexec`, `gitutil`, `httpjson`, `platform/originpolicy` all have `[]` internal deps; `telemetry` and `platform/otel` depend on `internal/effects` and are replaced in ops by pure OTel `internal/ops/opskit/telemetry`. |
| V23 | Exact caller audit for rows 1, 2, and 6 packages inside `internal/ops/` (prod files) | Per-package `grep -rln` on `443bb8f83` | Confirmed: `pipeline` (`cli/cache_compile.go`), `embedprefix` (`cli/cache_ops.go`), `prompt` (`eval_harness/*`, `cli/eval_suite_agent.go`, `cli/microrag.go`), `stdlibroot` (`eval_harness/runner.go`, `executor/environment.go`), `ai/chatgpt` (`executor/motoko/provider_preflight.go`), `builtins` (`cli/shims.go`, `cli/microrag.go`, `cli/doctor.go`), `display` (`cli/coordinator_list.go`, `cli/eval_tools.go`), `eval` (`cli/coordinator_approvals_engine.go`), `effects` (`coordinator/secret_approval.go`, `cli/microrag.go`, `cli/cache*.go`), `clikit` (`cli/register.go`, `cli/shims.go`). |
| V24 | Symbol-level audit of `secret_approval.go`, `coordinator_approvals_engine.go`, and `microrag` | `grep -n` on all 3 files + `go list ./internal/ops/microrag/...` + `grep -rn 'internal/ops/microrag' internal/ cmd/` | Confirmed: (1) `coordinator/secret_approval.go:66` uses ONLY `effects.SecretApprover` (1-method interface → type alias in `pkg/embed`). (2) `cli/coordinator_approvals_engine.go:133` uses ONLY `eval.Value` in `recordFields(v eval.Value)` → replaced by `pkg/embed.RecordFields`/`ToGo`. (3) `internal/ops/microrag` (1,406 prod LOC) has 0 imports of other `internal/ops/*` packages, is already imported by public `cmd/ailang-microrag-mcp/main.go:27`, and `cli/microrag.go` uses `effects.BrainStore`/`prompt`/`builtins`/`platform/sharedmem` — keeping `microrag` public (D9) clears all 4 edges cleanly. |
| V25 | Every `internal/ops/...` file importing `eval_harness`, `eval_analysis`, `eval_analyzer`, or `browser` outside those 4 dirs | `grep -rln` across `internal/ops/` + `grep -n 'eval_harness' internal/ops/quorum/{call,run}.go` | Confirmed: ONLY `internal/ops/cli/{eval*,browser_profile}.go` (fleet-wired ones will import `pkg/evalsuite`) and `internal/ops/quorum/{call,run}.go` (uses ONLY `eval_harness.ModelConfig` & `InitModelsConfig`, which switch directly to `pkg/modelreg`). |
| V26 | Test LOC split across public-kept vs. private-extracted `internal/ops/` packages | Python test-LOC walk over `internal/ops/` | Confirmed: public-kept non-CLI (`astedit`, `browser`, `eval_*`, `executor`, `microrag`) = **46.5k test LOC**; private non-CLI ops = **77.8k test LOC**; `cli` tests = **14.4k** (post-`#2911`, mostly ops CLI → ~14k private) = **~92k test LOC** extracted. |
| V27 | Cross-process data-coupling check on row-5 utilities + `clikit` linkage | `go list -tags ailang_lang -deps ./cmd/ailang \| grep clikit` + `head -n 35 internal/ops/cli/shims.go` + on-disk state audit | Confirmed: (1) `statedir` (85 LOC, `~/.ailang/state/` paths + `AILANG_STATE_DIR`), `sqliteopen` (171 LOC, WAL/busy-timeout pragmas on shared SQLite DBs), and `simhash` (139 LOC, persisted content fingerprints) are cross-process contracts shared by public binaries and `ailang-ops` → promoted to `pkg/{statedir,sqliteopen,simhash}` (395 LOC total, 0 internal deps per V22). (2) `internal/clikit` is already linked by `-tags ailang_lang`; `internal/ops/cli/shims.go` is purely an M3b alias file for `internal/ops/cli` and is **deleted** in PR 3A-4 when `cmd/ailang-ops` defines its own command table (clearing `clikit` and `shims.go`'s `builtins` import cleanly). |
| V28 | Wholesale-moved infra trees (`tools/finetune/`, `deploy/`, `executor_oauth/`, `docker/`) audited for Go code & `internal/*` imports | `find tools/finetune deploy executor_oauth docker -name '*.go'` + `go list -f '{{.ImportPath}} -> {{.Imports}}' ./tools/finetune/...` | Confirmed: `deploy/`, `executor_oauth/`, `docker/` contain **0** `.go` files. `tools/finetune/` has **1** Go file (`tools/finetune/agenttask/main.go`), which imports ONLY `internal/ops/eval_harness` (switches to `pkg/evalsuite` in PR 3A-1). |

---

## 5. Solution Design

### 5.1 Target Architecture & Package Placement

```mermaid
flowchart LR
    subgraph PUBLIC["sunholo-data/ailang (Public, Apache-2.0 + NOTICE)"]
        LANG["Language Core & Local DX\ncompiler, types, internal/eval,\nVM, Z3, WASM, LSP, pkg, serveapi,\ninternal/microrag, internal/astedit\n(~275.5k prod LOC)"]
        PKG["Public Go API (pkg/)\n16 packages (incl. pkg/evalsuite)\n+ pkg/executor\n(~30k prod LOC)"]
        EVAL["Public Benchmark Impl\ninternal/evalsuite/{harness,analysis,\nanalyzer,browser} + cmd/ailang-eval\n(~35k prod LOC)"]
        BIN_LANG["ailang binary\n(-tags ailang_lang, ~64 MB)\ndelegates ops cmds -> ailang-ops"]
        LANG --> PKG
        EVAL --> PKG
        LANG --> BIN_LANG
    end

    subgraph PRIVATE_OPS["sunholo-data/ailang-ops (Private, Commercial)"]
        OPS["Ops & Cloud Platform\ncoordinator, observatory, server,\nstorage/firestore, messaging, pubsub,\nquota, quorum, claudegateway,\naccessapproval, riglock, riggate,\nfleet eval CLI (~131.4k prod LOC)"]
        INFRA["Cloud & R&D Trees\ndocker/, deploy/, executor_oauth/,\ntools/finetune/, cloudbuild-*.yaml"]
        BIN_OPS["ailang-ops binary\n(cmd/ailang-ops, ops-only)\ndelegates lang cmds -> ailang"]
        OPS --> BIN_OPS
    end

    subgraph PRIVATE_DEPLOY["sunholo-data/ailang-multivac (Private)"]
        TF["GCP / Terraform /\nscripts/release.sh promote"]
    end

    OPS -->|"go.mod require\ngithub.com/sunholo-data/ailang v1.6.x"| PKG
    BIN_OPS -.->|"exec delegation (AILANG_DELEGATED_FROM guard)"| BIN_LANG
    BIN_LANG -.->|"exec delegation (AILANG_DELEGATED_FROM guard)"| BIN_OPS
    TF -->|"consumes GAR images"| INFRA
```

#### Exact Package Placement & LOC Reconciliation (All 184,302 prod LOC of `internal/ops/` accounted for)

| Destination | Packages / Trees | Prod LOC | Rationale |
|---|---|---:|---|
| **Public `ailang` — Language Core & Local DX** | Existing `internal/*` (including `internal/eval` evaluator; V19) + `cmd/ailang` + `std/` + `examples/` + `prompts/` + `docs/` + **relocated `internal/astedit` (156)** + **`internal/microrag` (1,406) & `cmd/ailang-microrag-mcp` (D9)** + **`cmd/ailang/{cache*,doctor,microrag}.go`** | ~275.5k (+1.6k from `ops`) | Frictionless open-source language, local brain indexing, and local DX. |
| **Public `ailang` — Curated `pkg/` API** | 16 promoted packages from §5.2 rows 4, 7 & 8 (`pkg/embed`, `pkg/embedder`, `pkg/ai` + `factory`/`gemini`/`openai`, `pkg/modelreg`, `pkg/auth/gcp`, `pkg/policy`, `pkg/fileguard`, `pkg/riglease`, `pkg/pkgmeta`, `pkg/pkgmsg`, `pkg/version`, `pkg/evalsuite` facade, `serveapi` feedback hook) + **`pkg/executor` (16,537)** | ~30k (incl. 16.5k `executor` moved from `ops`) | Stable Go embedding, benchmark, and harness surface shared by `cmd/ailang-eval`, `ailang-world`, external Go callers, and `ailang-ops`. Zero GCP/Firebase modules reintroduced (V13). |
| **Public `ailang` — Benchmark Impl (`cmd/ailang-eval`)** | `internal/evalsuite/{harness (13,344), analysis (8,909), analyzer (1,352), browser (4,860)}` (**28,465 prod LOC**) + standalone eval CLI files (~6.5k prod LOC extracted cleanly from `eval*.go` / `browser*.go` with zero `observatory`/`messaging`/`riglock` imports; V21) | ~35.0k | ADR-003 Bucket 2; avoids cross-repo churn on language/prompt PRs. Excluded from `-tags ailang_lang` release binary (`ailang` stays ≤64 MB). |
| **Private `ailang-ops` — Cloud & Fleet Platform** | `coordinator` (32,844), `observatory` (18,087), `storage` (8,839), `messaging` (8,203), `server` (5,810), `quota` (3,176), `quorum` (2,345), `claudegateway` (1,375), `daemon` (1,202), `riglock` (1,145), `policytool` (1,125), `creditbudget` (1,123), `feedbackgate` (1,077), `claudehistory` (951), `websocket` (873), `notify` (866), `pubsub` (790), `dispatch` (647), `accessapproval` (529), `riggate` (370), `feedback` (317), `bestof` (178), `approvaltoken` (131), `credentiallease` (54), `mapval` (101), `opsconfig`, `opskit`, `opstest`, + ops CLI & fleet-wired eval commands (~38.5k LOC; V21) & `cmd/ailang-ops` | **~131.4k** | Commercial control plane, hosted execution, billing/quota governance, multi-tenant observatory, and fleet-wired eval runners (`1.6k + 28.5k + 16.5k + 6.5k + 131.4k ≈ 184.5k` incl. `mapval`). |
| **Private `ailang-ops` — Infra & R&D Trees** | `docker/`, `deploy/`, `executor_oauth/`, `tools/finetune/`, `cloudbuild-dev.yaml`, `cloudbuild-release.yaml`, `cloudbuild-registry-validator.yaml` | — | Cloud Build builds all Cloud Run images from `ailang-ops`; proprietary fine-tuning recipes stay private. |
| **Private `ailang-multivac`** | Unchanged (Terraform, Cloud Run services, `scripts/release.sh promote`) | — | Updated in Stage 3C to promote `ailang-ops` image tags. |

---

### 5.2 Exact 48 → 0 Cross-GOOS `internal/*` Seam Clearance Matrix (40 Prod + 4 Test-Only + 4 Post-Move `evalsuite`)

Every single one of the **44** existing non-ops `internal/*` packages directly imported across `Imports`, `TestImports`, and `XTestImports` under `GOOS={linux,darwin,windows}` on `443bb8f83` (V3, V20, V23, V24) **plus** the **4** packages created when `eval_*`/`browser` leave `internal/ops/` (V25) has one exact, verified disposition:

| # | Disposition | Count | Exact Packages | Exact Verified Action in Stage 3A |
|---|---|---:|---|---|
| 1 | **Eliminated by moving language/local-DX tools back to `ailang`** | **5** (prod) | `ast`, `lexer`, `parser`, `pipeline`, `embedprefix` | Move `internal/ops/astedit` → `internal/astedit` (clears `ast`/`lexer`/`parser`; V4). Move `internal/ops/cli/cache*.go` → `cmd/ailang/` (sole callers of `pipeline` & `embedprefix`; V23). |
| 2 | **Eliminated by keeping `evalsuite` + `executor` + `microrag` + `doctor` public in `ailang` and deleting `shims.go`** | **4** (prod) | `prompt`, `stdlibroot`, `ai/chatgpt`, `builtins` | `stdlibroot` & `ai/chatgpt` stay with `evalsuite`/`pkg/executor` (V23). `cli/doctor.go` and `cli/microrag.go` (D9, V24) stay on the public side; `cli/shims.go` (M3b alias shim) is deleted in PR 3A-4 (V27), eliminating **all** `prompt` and `builtins` imports from private ops with zero runtime CLI exec dependency. |
| 3 | **Moved directly into `internal/ops/` (verified ops-only)** | **1** (prod) | `mapval` | `mapval` (101 prod LOC) has 0 non-ops callers (V5); moves straight into `internal/ops/mapval`. |
| 4 | **Promoted to public `pkg/` (or `serveapi`) in `ailang`** | **17** (prod) | `embed`, `embedder`, `ai`, `ai/factory`, `ai/gemini`, `auth/gcp`, `modelreg`, `policy`, `fileguard`, `riglease`, `pkg` (thin `pkg/pkgmeta`), `pkgmsg`, `version`, `apiserver` (via `serveapi` feedback hook), **`statedir`, `sqliteopen`, `simhash`** | Clean public Go API with `doc.go`. `internal/embedder` stays public as `pkg/embedder` (V14). `internal/ops/policy` (495 LOC) merges into `pkg/policy` (V8). `statedir`, `sqliteopen`, and `simhash` (395 LOC total, 0 internal deps; V22, V27) are promoted as cross-process data contracts so public binaries and `ailang-ops` never drift on state paths, SQLite pragmas, or persisted SimHash fingerprints. Zero of the 23 ops-only Go modules are reintroduced (V13). |
| 5 | **Split or owned in `internal/ops/` (`opsconfig` + `opskit`)** | **10** (prod) | `config` (→ `opsconfig`), `strutil`, `proctree`, `gitexec`, `gitutil`, `httpjson`, `platform/originpolicy`, `display`, `telemetry`, `platform/otel` | `config` splits into language vs `internal/ops/opsconfig` (D4). The 7 stateless pure-Go leaf helpers (`strutil`, `proctree`, `gitexec`, `gitutil`, `httpjson`, `originpolicy`, `display`; V22, V23) move into `internal/ops/opskit/` (no shared persisted data). `telemetry` and `platform/otel` (which depend on `internal/effects`; V22) are replaced in ops by pure OTel `internal/ops/opskit/telemetry` preserving standard W3C `traceparent` propagation. |
| 6 | **Replaced via verified `pkg/embed` symbols or standalone `cmd/ailang-ops`** | **3** (prod) | `effects`, `eval`, `clikit` | `coordinator/secret_approval.go:66` uses ONLY `effects.SecretApprover` (V24) → re-exported via `type SecretApprover = effects.SecretApprover` in `pkg/embed`. `cli/coordinator_approvals_engine.go:133` uses ONLY `eval.Value` (V24) → replaced by `pkg/embed.RecordFields`. `cmd/ailang-ops` owns its own CLI dispatch table (no `clikit` needed; V23). |
| 7 | **Test-only imports (`TestImports` / `XTestImports`; V20)** | **4** (test) | `ai/openai`, `testutil`, `iface`, `platform/sharedmem` | `ai/openai` promotes with `pkg/ai/*`. `testutil` (28 ops test files) copies its env/home helpers into `internal/ops/opstest/`. `iface` (`messaging/contracts_marker_test.go:6`) reads contract markers via `pkg/pkgmeta`. `platform/sharedmem` (`cli/microrag_test.go:10`) stays public with `microrag` (D9, V24). |
| 8 | **Post-move edges created when `eval_*`/`browser` leave `internal/ops/` (V25)** | **4** (post-move) | `eval_harness`, `eval_analysis`, `eval_analyzer`, `browser` | `internal/ops/quorum/{call,run}.go` drops `eval_harness` by importing `pkg/modelreg` directly for `ModelConfig` + `InitModelsConfig` (V25). Fleet-wired eval CLI files remaining in `ailang-ops` import the narrow public **`pkg/evalsuite`** facade (which wraps `internal/evalsuite/{harness,analysis,analyzer,browser}` and exports runner entry points, result types, `ChainSummaryReader`, and sink/lock/notifier hooks) — 100% legal Go visibility, 0 `internal/` imports. |

**Verification sum: `5 + 4 + 1 + 17 + 10 + 3 = 40 prod` + `4 test-only` + `4 post-move evalsuite` = `48 → 0`.**

#### Resolving the Reverse Edges (`evalsuite` / `executor` / `eval CLI` → `ops`)
1. **`executor/{motoko,pi,opencode}` → `internal/ops/riglock` (3 sites; V6):** Inject `pkg/riglease.Acquirer`. **No silent no-op fallback:** when a rig-bound local executor (`ollama` / rig lane) runs with `Acquirer == nil`, it **fails loud** with a structured error (`rig lease required; inject riglease.Acquirer or pass --no-rig-lease`), requiring an explicit `--no-rig-lease` opt-out for non-rig dev runs. `ailang-ops` injects `riglock` by default.
2. **`eval_harness/harm_class.go` → `internal/ops/policy` (1 file; V8):** Resolved automatically by merging `internal/ops/policy` into `pkg/policy`.
3. **`eval_analysis/{headline_kpi.go,loader_chains.go}` → `internal/ops/observatory` (2 files; V7):** Resolved unconditionally per D8 via `pkg/evalsuite.ChainSummaryReader` (exported in `pkg/evalsuite`, implemented locally by `internal/evalsuite/analysis` and by `ailang-ops/observatory`).
4. **Eval CLI split (V21, V25):** Standalone public eval commands in `cmd/ailang-eval` call `pkg/evalsuite` + `pkg/executor` with local JSON output (zero `observatory`/`messaging`/`riglock`/`claudehistory` imports). Fleet-wired eval commands (`eval-chains`, `eval-observatory`, `eval-suite --observatory/--riglock`, `eval-benchmark` with `claudehistory`) live in `ailang-ops` calling `pkg/evalsuite` + `pkg/executor` — legally crossing the module boundary through `pkg/`, never `internal/evalsuite`.

---

### 5.3 Conflict Surface & Operational Guardrails

1. **Namespace collision avoided (`internal/eval` vs. `internal/evalsuite` / `pkg/evalsuite`; V19):**
   - `internal/eval` is the existing AILANG tree-walking evaluator linked into `-tags ailang_lang ./cmd/ailang`. The benchmark implementation MUST live under `internal/evalsuite/{harness,analysis,analyzer,browser}` with its narrow public facade at `pkg/evalsuite`, NEVER under `internal/eval/...`, so `TestLanguageBinaryIsALeaf` can cleanly forbid `internal/evalsuite/...` and `pkg/evalsuite/...` while allowing `internal/eval`.
2. **Bidirectional exec delegation & ping-pong loop guard (no silent fallback, bounded execution):**
   - `ailang` → `ailang-ops`: `cmd/ailang/ops_absent.go` (`delegateOrExit`, V15) checks `isSameExecutable` (`ops_absent.go:84`) AND sets **`AILANG_DELEGATED_FROM=ailang`** before `exec`. If `AILANG_DELEGATED_FROM` is already set when `ailang` attempts to delegate, it **refuses immediately with exit code 2** (`"ailang %s: delegation loop detected (already delegated from %s) — version mismatch between ailang and ailang-ops; upgrade both binaries"`). If `ailang-ops` is absent, exits `2` with `"ailang %s: requires ailang-ops (private CLI from sunholo-data/ailang-ops; not found beside ailang or on PATH)"`.
   - `ailang-ops` → `ailang`: `cmd/ailang-ops` implements the exact mirror (`findLangBinary`, `isSameExecutable`, `AILANG_DELEGATED_FROM=ailang-ops`, exit `2` on loop or absent peer).
   - Process replacement uses `syscall.Exec` on Unix and `exec.Command` with inherited stdio/signal forwarding on Windows.
3. **`.golangci.yml` `forbidigo` env-var rule vs. `opsconfig` (V16):**
   - Splitting `internal/ops/opsconfig/` requires adding `internal/ops/opsconfig/` to `.golangci.yml` `forbidigo` exemptions in PR 3A-3 (and carrying it to `ailang-ops/.golangci.yml` in Stage 3B). `pkg/statedir/` keeps its exemption in public `ailang`.
4. **`TestLanguageBinaryIsALeaf` & binary size / surface gates:**
   - PR 3A-1 extends `TestLanguageBinaryIsALeaf` (`internal/diag/closure_test.go`) to assert that `go list -tags ailang_lang -deps ./cmd/ailang` links **0** packages under `internal/ops/...`, `internal/evalsuite/...`, `pkg/evalsuite/...`, or `pkg/executor/...` (while explicitly permitting `internal/eval`). Moving `cache*`, `doctor`, and `microrag` into public `ailang` must keep `-tags ailang_lang ./cmd/ailang` ≤ 68 MB (measured in PR 3A-1; if `microrag` adds >2 MB, gate `brain`/`microrag` in `cmd/ailang-microrag-mcp` or behind `!ailang_lang`).
   - `make docs-cli`, `make freeze-surface` (`.surface-golden/cli.json`), and `make gen-architecture-closure` (`ARCHITECTURE.md`) are regenerated in each Stage 3A / 3C PR that changes command tables or package layout.
5. **Cross-process state contracts vs. stateless ops helpers (V27):**
   - Any package defining persisted on-disk paths, SQLite open modes/pragmas, or persisted hashes (`pkg/statedir`, `pkg/sqliteopen`, `pkg/simhash`) is promoted to ONE shared public `pkg/` implementation. Only stateless helpers (`strutil`, `proctree`, `gitexec`, `gitutil`, `httpjson`, `originpolicy`, `display`) and standard W3C OTel setup (`opskit/telemetry`) are ops-owned. Stage 3A-4 includes a two-binary integration test running `ailang` and `ailang-ops` against one temporary `HOME` to verify identical resolved state paths, mutual SQLite readability, and W3C `traceparent` continuity.
6. **Git history scope (ADR-003):**
   - Public git history in `sunholo-data/ailang` is **not rewritten**; historical commits remain Apache-2.0. Stage 3C removes the private trees from `HEAD` going forward so all future commercial/ops commits land exclusively in private `sunholo-data/ailang-ops`.

---

### 5.4 Implementation Plan (3 Reversible Stages)

#### Stage 3A — Seam Hardening Inside `sunholo-data/ailang` (Zero Infra Risk)
Executed as **4 small, independently reviewable PRs** on `sunholo-data/ailang` (all existing CI, releases, and Cloud Run builds remain green after every PR):

- **PR 3A-1 — Rehome language, microrag, evalsuite, and ops-only packages:**
  - Move `internal/ops/astedit` → `internal/astedit`, `internal/ops/microrag` → `internal/microrag` (updating `cmd/ailang-microrag-mcp`; D9), and `internal/ops/cli/{cache*,doctor,microrag*}.go` → `cmd/ailang/`.
  - Move `internal/ops/{eval_harness,eval_analysis,eval_analyzer,browser}` → `internal/evalsuite/{harness,analysis,analyzer,browser}`, introduce the narrow public **`pkg/evalsuite`** facade (including `ChainSummaryReader`, D8), and wire standalone `cmd/ailang-eval` (D7, V21).
  - Switch `internal/ops/quorum/{call,run}.go` from `eval_harness.ModelConfig` to `internal/modelreg` (ready for `pkg/modelreg` in PR 3A-2; V25), switch `tools/finetune/agenttask/main.go` to `pkg/evalsuite` (V28), and route fleet-wired ops eval CLI files through `pkg/evalsuite` (verifying `cmd/ailang-eval` and remaining ops CLI compile independently with zero shared unexported helpers).
  - Move `internal/mapval` → `internal/ops/mapval` (V5).
  - Extend `TestLanguageBinaryIsALeaf` to assert zero `internal/ops/...`, `internal/evalsuite/...`, `pkg/evalsuite/...`, and `pkg/executor/...` linkage under `-tags ailang_lang` (allowing `internal/eval`; V19).
- **PR 3A-2 — Promote curated `pkg/` API + `pkg/executor`:**
  - Promote the 15 remaining packages in §5.2 rows 4 & 7 (`pkg/embed` with `type SecretApprover = effects.SecretApprover` & `RecordFields`, `pkg/embedder`, `pkg/ai`, `pkg/ai/factory`, `pkg/ai/gemini`, `pkg/ai/openai`, `pkg/auth/gcp`, `pkg/modelreg`, `pkg/policy`, `pkg/fileguard`, `pkg/riglease`, `pkg/pkgmeta`, `pkg/pkgmsg`, `pkg/version`, and `serveapi` feedback-tool hook).
  - Move `internal/ops/executor` → `pkg/executor`, replacing its 3 `riglock` imports with `pkg/riglease.Acquirer` injection (fail-loud without `--no-rig-lease`).
- **PR 3A-3 — Split `opsconfig`, own `opskit`/`opstest`, clear `effects`/`eval`/`iface`:**
  - Create `internal/ops/opsconfig` for ops env vars, add `internal/ops/opsconfig/` and `internal/ops/opskit/statedir/` to `.golangci.yml` `forbidigo` exemptions (V16), and prune ops-only env vars from `internal/config`.
  - Create `internal/ops/opskit/` for the 10 pure-Go leaf utilities + pure OTel `opskit/telemetry` (zero `internal/effects` deps; V22) and `internal/ops/opstest/` for test helpers (`testutil` replacement; V20).
  - Switch `coordinator/secret_approval.go:66` to `pkg/embed.SecretApprover`, `cli/coordinator_approvals_engine.go:133` to `pkg/embed.RecordFields`, and `messaging/contracts_marker_test.go:6` to `pkg/pkgmeta` (V20, V24).
- **PR 3A-4 — Standalone `cmd/ailang-ops` + Direct-Import Extraction Gate:**
  - Create `cmd/ailang-ops/main.go` (ops-only binary registering ops commands + hosted `serve-api` with `submit_feedback` hook + fleet eval commands via `pkg/evalsuite`, delegating language commands to `ailang` with `isSameExecutable` + `AILANG_DELEGATED_FROM` loop guard and exit-2 error if absent). Add matching `AILANG_DELEGATED_FROM` guard to `cmd/ailang/ops_absent.go`.
  - Add `TestOpsHasZeroInternalImports` in `internal/diag/closure_test.go` using **`go list -json ./cmd/ailang-ops/... ./internal/ops/...`** across `GOOS={linux,darwin,windows}` to inspect each package's **direct `Imports`, `TestImports`, and `XTestImports`** — rejecting any direct import of `github.com/sunholo-data/ailang/internal/...` outside `internal/ops/...` (while legally allowing transitive imports through `pkg/*`, e.g. `cmd/ailang-ops → pkg/evalsuite → internal/evalsuite` or `pkg/embed → internal/eval`). Include unit fixtures verifying both acceptance of a `pkg/` wrapper with internal transitive deps and rejection of a direct `internal/` import.
  - **Pre-tag dual smoke proof (both extracted AND pruned sides):**
    1. *Extracted ops build:* Copy `cmd/ailang-ops`, `internal/ops`, and `tools/finetune` into a temporary module outside the repo with `GOWORK=off` and a temporary `replace github.com/sunholo-data/ailang => <checkout>` pinned to the PR-3A-4 commit, rewrite `internal/ops` → module-local `internal`, and verify `go build ./... && go test ./...` passes cleanly.
    2. *Pruned public build:* In a second temporary copy of `sunholo-data/ailang` with `internal/ops/`, `cmd/ailang-ops/`, and `tools/finetune/` deleted and `go mod tidy` run, verify `go build ./... && go test ./...` passes and `go.mod` drops to ≤76 requires (proving zero surviving public-to-private dependencies BEFORE Stage 3B/3C).
  - Delete `internal/ops/cli/shims.go` (V27) and add the two-binary shared-HOME contract test (`ailang` + `ailang-ops` verifying identical state paths, SQLite interop, and W3C `traceparent`).
  - Tag `v1.6.0` (or `v1.6.0-rc.1`) on `sunholo-data/ailang`.

#### Stage 3B — Shadow-Standup `sunholo-data/ailang-ops` on DEV (Zero Prod Downtime)
- Record the exact copy SHA from `sunholo-data/ailang` and **freeze** `internal/ops/`, `cmd/ailang-ops/`, `docker/`, `deploy/`, `executor_oauth/`, `tools/finetune/`, and `cloudbuild-*.yaml` in public `sunholo-data/ailang` via a temporary CI path check (any emergency prod hotfix during the 3B window requires a paired PR in `ailang-ops`; Stage 3C-prune is blocked if any unported diff exists since the copy SHA).
- Initialize `go.mod` (`module github.com/sunholo-data/ailang-ops`, `require github.com/sunholo-data/ailang v1.6.0` — no `replace`) in private `sunholo-data/ailang-ops`.
- Copy `cmd/ailang-ops/`, `internal/ops/` (as `internal/`), `docker/`, `deploy/`, `executor_oauth/`, `tools/finetune/`, and `cloudbuild-{dev,release,registry-validator}.yaml` into `sunholo-data/ailang-ops`.
- Update `docker/Dockerfile.*` so images install **both** pinned `ailang` (from `v1.6.0` release or `go build`) and newly built `ailang-ops` into `/usr/local/bin/`, preserving PR #2899–#2901's warm Motoko cache (`-buildvcs=false` + cross-inode guard + stamped `motoko_commit`).
- Add `docker/Dockerfile.coordinator` replacing the Google Buildpacks `pack` step (D5, V18).
- Wire GitHub Actions CI (`test`, `lint`, `build`, `govulncheck`) on `sunholo-data/ailang-ops`.
- Point `ailang-multivac-dev` Cloud Build trigger at `sunholo-data/ailang-ops` (leaving `ailang-multivac` PROD untouched on `sunholo-data/ailang`).
- **Live DEV verification gate:** Verify `dashboard-dev` (`/health` 200), `mcp-dev` (`/mcp` with `submit_feedback`), `coordinator-dev` (from `Dockerfile.coordinator`), `agent-motoko-dev` (0 `CACHE_WRITE_FAILED` + stamped `motoko_commit`), and `registry-validator-dev`.

#### Stage 3C — Cutover (3C-1) & Prune Public `sunholo-data/ailang` (3C-2)
- **3C-1 (Prod Cutover — instant rollback retained):**
  - Record the last green public-built prod image tag (`LAST_PUBLIC_TAG`, e.g. `v1.6.0`) in `ailang-multivac` before switching.
  - Switch `ailang-multivac` Cloud Build release trigger & `scripts/release.sh promote` to consume `sunholo-data/ailang-ops` images; promote once to prod and verify prod `/health` + `/mcp` (with `submit_feedback`) + `coordinator` + `agent-motoko`.
  - *Prod rollback procedure if anything regresses:* `YES=1 ./scripts/release.sh promote core <LAST_PUBLIC_TAG>` in `sunholo-data/ailang-multivac` immediately restores the last public-built images (still retained in Artifact Registry) with zero rebuild.
  - Install `ailang-ops` on Mac Studio from `sunholo-data/ailang-ops` checkout and verify active Studio LaunchAgents (`coordinator`, `server`, `rig-gate`, `rig-watchdog`).
- **3C-2 (Prune Public Repo — only after 3C-1 prod is verified & zero unported diffs exist since copy SHA):**
  - Remove the temporary Stage 3B freeze check and delete `internal/ops/`, `cmd/ailang-ops/`, `docker/`, `deploy/`, `executor_oauth/`, `tools/finetune/`, `cloudbuild-*.yaml` from `sunholo-data/ailang`.
  - Update `.github/workflows/release.yml` to publish only `ailang` (no public `ailang-ops` tarballs).
  - Run `go mod tidy` → verify root `go.mod` drops from **99 → ≤76** modules (all 23 GCP/Firebase/Envoy ops modules gone, zero `go.work`).
  - Regenerate `ARCHITECTURE.md`, `docs/docs/reference/cli.md`, `.surface-golden/cli.json`, and update [ADR-003](../../decisions/ADR-003-open-core-repository-boundary.md) to mark Phase 3 complete.

---

## 6. Axiom Compliance

### 6.1 Language Axioms (A1–A12)
No AILANG language syntax, type-system, or runtime semantics change:

| Axiom | Score | Rationale |
|---|---:|---|
| A1 Determinism | 0 | No change to compiler/evaluator/VM/SMT determinism. |
| A2 Replayability | 0 | Trace/replay behavior unchanged. |
| A3 Effect Legibility | +1 | Capability/policy primitives (`pkg/policy`, `pkg/embed`) become explicit public boundaries. |
| A4 Explicit Authority | +1 | Cloud/enterprise authority surfaces (Firestore, Secret Manager, credit gateways, OAuth) move to private repo. |
| A5 Bounded Verification | 0 | `ailang check` / `ailang verify` unchanged. |
| A6 Safe Concurrency | 0 | No concurrency model change. |
| A7 Machines First | +1 | Public `ailang` repo shrinks by ~131.4k prod LOC and 23 GCP modules. |
| A8 Minimal Syntax | 0 | Zero syntax changes. |
| A9 Cost Visibility | 0 | Budget/quota tooling preserved (`ailang quota` in `ailang-ops`). |
| A10 Composability | +1 | Unidirectional DAG (`ailang-ops → ailang/pkg/*`). |
| A11 Structured Failure | +1 | Delegation (`AILANG_DELEGATED_FROM` + exit 2) and rig-lease boundaries fail loud rather than silent fallback. |
| A12 System Boundary | +1 | Enforces the open-core boundary across Git repos, Go modules, and release artifacts. |

**Net Language Axiom Score: +6 (0 violations, passes ≥ +2 gate).**

### 6.2 Platform / Operational Axioms
- **Minimal frozen core (trade-off acknowledged):** Promoting 16 packages (incl. narrow `pkg/evalsuite`) + `pkg/executor` (~30k prod LOC) enlarges the public Go surface compared to an all-`internal/` monorepo. Mitigated by keeping the 10 leaf utilities + `opskit/telemetry` + `opstest` ops-local (rows 5 & 7), keeping benchmark internals behind `internal/evalsuite/`, and keeping `cmd/ailang` internal (D2), so only narrow embedding/AI/executor/eval/policy contracts enter `pkg/`.
- **No silent fallbacks:** Peer-binary delegation (`ailang ↔ ailang-ops`, exit 2 on absent peer or loop) and `riglease.Acquirer` (fail-loud unless `--no-rig-lease` is passed) explicitly refuse silent degradation.
- **Bounded execution & verification:** `AILANG_DELEGATED_FROM` guarantees ≤1 exec hop (zero ping-pong loops). Every stage has a deterministic, machine-checked exit gate (`TestOpsHasZeroInternalImports`, `GOWORK=off` temp-module build, live DEV smoke checks) before advancing.

---

## 7. Risks & Rollback Plan

| Risk | Likelihood | Impact | Mitigation / Rollback |
|---|---|---|---|
| Public `pkg/` API churn during early v1.6.x | Medium | Medium | Keep `pkg/` surface minimal (rows 4, 7, 8 + `pkg/executor`) and bump `ailang` semver cleanly; local cross-repo development may use an uncommitted sibling `go.work` without shipping `go.work` in either repo. |
| `Dockerfile.coordinator` diverges from Buildpacks env/certs/user | Low | High | Verified end-to-end on `ailang-multivac-dev` in Stage 3B before touching prod; prod stays on `ailang` until Stage 3C cutover. |
| Docker images need both `ailang` and `ailang-ops` | Medium | Medium | Stage 3B Dockerfiles install pinned `ailang` + newly built `ailang-ops` into `/usr/local/bin/` and preserve PR #2899–#2901's warm Motoko cache (`-buildvcs=false`, cross-inode guard, stamped `motoko_commit`). |
| Public eval packages re-inflate `-tags ailang_lang` binary | Low | Medium | `TestLanguageBinaryIsALeaf` extended in PR 3A-1 to forbid `internal/ops/...`, `internal/evalsuite/...`, `pkg/evalsuite/...`, and `pkg/executor/...` under `-tags ailang_lang` (while allowing `internal/eval`). |
| Cross-version delegation ping-pong between mismatched `ailang` & `ailang-ops` | Low | High | `AILANG_DELEGATED_FROM` env guard caps delegation at 1 hop and exits 2 with a clear version-mismatch error (§5.3). |
| Studio `launchd` agents break during Stage 3C | Low | Medium | Keep Studio `tools/launchd/` eval/rig scripts (`nightly-eval.sh`, `os-rotation-filler.sh`, `dev.ailang.external-refs.plist`) working in place; test `ailang-ops` binary on Studio before pruning `ailang`. |
| **Rollback:** Stage 3A is pure internal refactoring (`git revert`). Stage 3B runs strictly in parallel on DEV (zero prod impact). Stage 3C executes only after Stage 3B DEV is 100% green. | — | — | Zero big-bang risk. |

---

## 8. Success Criteria

- [x] **Stage 3A:** `TestOpsHasZeroInternalImports` passes across `GOOS={linux,darwin,windows}` inspecting direct `Imports`, `TestImports`, and `XTestImports` of `./cmd/ailang-ops/...` and `./internal/ops/...` (plus positive/negative unit fixtures).
- [x] **Stage 3A:** Pre-tag temporary extracted module smoke build with `GOWORK=off` and local `replace github.com/sunholo-data/ailang => <checkout>` passes `go build ./... && go test ./...`.
- [x] **Stage 3A:** Extended `TestLanguageBinaryIsALeaf` passes (`ailang -tags ailang_lang` ≤ 64 MB; 0 packages from `internal/ops/...`, `internal/evalsuite/...`, `pkg/evalsuite/...`, or `pkg/executor/...`; `internal/eval` permitted).
- [x] **Stage 3A:** Standalone `cmd/ailang-eval` and `cmd/ailang-microrag-mcp` pass tests inside `sunholo-data/ailang` with zero imports of `internal/ops/`.
- [x] **Stage 3A:** Bidirectional delegation loop-guard test passes (`AILANG_DELEGATED_FROM` prevents ping-pong loops and exits 2).
- [x] **Stage 3B:** Private `sunholo-data/ailang-ops` CI (`go test ./...`, `lint`, `govulncheck`) is green against published `github.com/sunholo-data/ailang@v1.6.x` (no `replace`).
- [x] **Stage 3B:** All Cloud Run services (`dashboard`, `mcp` with `submit_feedback`, `coordinator` from `Dockerfile.coordinator`, `executor-mcp`, `agent-motoko`, `registry-validator`) pass live smoke checks on `ailang-multivac-dev` from `ailang-ops` images.
- [x] **Stage 3C:** `ailang-multivac` prod promotion succeeds from `ailang-ops` images and prod `/health` + `/mcp` verify green.
- [x] **Stage 3C:** `internal/ops/`, `cmd/ailang-ops/`, `docker/`, `deploy/`, `executor_oauth/`, `tools/finetune/`, and `cloudbuild-*.yaml` are deleted from `sunholo-data/ailang`; root `go.mod` `require` count drops from 99 to ≤76 with all 23 GCP/Firebase/Envoy ops modules removed and zero `go.work`.
- [x] **Stage 3C:** [ADR-003](../../decisions/ADR-003-open-core-repository-boundary.md) updated to mark Phase 3 complete; `ARCHITECTURE.md`, `docs/docs/reference/cli.md`, and `.surface-golden/cli.json` regenerated and green in CI.

---

## 9. Related Documents

- [ADR-003: Open-Source vs. Closed-Source Boundary](../../decisions/ADR-003-open-core-repository-boundary.md) — Governing Open-Core decision, forward-only git history note, and 4-bucket placement rubric.
- [M-PLATFORM-SPLIT (M0–M4)](../v1_1_0/m-platform-split.md) — Phase 2 technical seam design, Decision D6 (hosted MCP `submit_feedback`), and two-binary split (shipped in v1.4.0).
- [M-PLATFORM-SPLIT M5 Deferral Runbook](../v1_4_0/m-platform-split-m5-nested-module.md) — Decision D5 rationale for skipping nested `internal/ops/go.mod` in favor of Phase 3 cross-repo extraction.
- PR `#2911` (`443bb8f83`) — Legacy `launchd` mission runner retirement and relocation of `internal/ops/{policy,quorum,quota}`.
