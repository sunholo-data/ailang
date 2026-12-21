# M-PLATFORM-SPLIT M5: Nested `internal/ops/go.mod` — Deferral Rationale & Execution Runbook

**Status**: Deferred (Decision D5 — Mark, 2026-12-21)
**Target**: Future (post-v1.4.0, trigger-driven — see §3)
**Priority**: P3 (optional follow-up to M0–M4 + M3b)
**Parent design doc**: [m-platform-split.md](../v1_1_0/m-platform-split.md) (§3 Option A, §7 M5, §8 D5)
**Repository boundary ADR**: [ADR-003-open-core-repository-boundary.md](../../decisions/ADR-003-open-core-repository-boundary.md)
**Measured on**: `origin/dev` @ `4fa7da4be` (post-M4, with M3b in PR #2883)

---

## 1. Executive Summary

Milestones **M0–M4** (PR #2872, PR #2874, PR #2881) and **M3b** (PR #2883) already achieve the practical goals of the platform split without splitting `go.mod`:

| Property | Measured after M0–M4 + M3b | Would M5 improve it? |
|---|---|---|
| Language-only binary (`ailang`, `-tags ailang_lang`) | **64 MB** (vs 111 MB full, **-42%**) | No — same bytes |
| `internal/ops/*` packages linked in `ailang` | **0** (CI-gated by `TestLanguageBinaryIsALeaf`) | No — already 0 |
| Third-party Go modules linked in `ailang` | **68** (vs 91 in `ailang-ops`) | No — same 68 |
| Codebase isolation | **894 prod files / 194,352 LOC** under single `internal/ops/` prefix (`cmd/ailang` down -65% to 26.5k LOC) | No — already isolated |
| Root `go.mod` `require` count | **99** | **Yes: 99 → ~76 (-23 ops-only modules)** |
| Downstream `go get github.com/sunholo-data/ailang` / Dependabot surface | Sees all 99 modules (including 23 ops-only GCP/Firebase/Envoy modules) | **Yes: drops those 23 modules** |

**Decision (D5, 2026-12-21):** Skip M5 while `internal/ops/` remains in this repository. The 23-module `go.mod` reduction does not yet justify the ongoing multi-module build, CI, Cloud Buildpacks, and `go.work` tax. Revisit only when one of the concrete triggers in §3 fires.

---

## 2. Why M5 Is Too Much Friction Today

Five concrete costs — each measured directly against this codebase — make a nested `internal/ops/go.mod` negative-ROI right now:

### 2.1 Modest net dependency reduction (99 → ~76, only -23 modules)
Even with M5, root `go.mod` **still retains** OTel, gRPC, SQLite (`go-sqlite3`), and WebSocket (`gorilla/websocket`) because `internal/platform/{otel,sharedmem,streamws}` are language-binary dependencies (used by `ailang run` / `serve-api`, explicitly kept on the language side in `m-platform-split.md` §10).

The exact 23 modules M5 would remove from root `go.mod` (measured via `go list -deps` diff of `./cmd/ailang` vs `-tags ailang_lang ./cmd/ailang`):
- GCP ops clients (11): `cloud.google.com/go`, `cloud.google.com/go/{firestore,iam,longrunning,monitoring,pubsub,pubsub/v2,run,secretmanager,storage}`, `google.golang.org/genproto`
- Auth / Firebase / Envoy / OTel GCP metric exporter (12): `firebase.google.com/go/v4`, `cel.dev/expr`, `github.com/cncf/xds/go`, `github.com/envoyproxy/go-control-plane/envoy`, `github.com/envoyproxy/protoc-gen-validate`, `github.com/go-jose/go-jose/v4`, `github.com/golang-jwt/jwt/v4`, `github.com/GoogleCloudPlatform/opentelemetry-operations-go/exporter/metric`, `github.com/MicahParks/keyfunc`, `github.com/spiffe/go-spiffe/v2`, `go.opencensus.io`, `go.opentelemetry.io/contrib/detectors/gcp`

None of these 23 modules are compiled into the release `ailang` binary today. M5 only removes them from `go.mod` / `go.sum` metadata.

### 2.2 Go's `go mod tidy` rule forbids root `cmd/ailang` from importing `internal/ops` (V11)
As verified in `m-platform-split.md` §3 Option A / V11, `go mod tidy` walks **all** Go files in a module — including `//go:build !ailang_lang` files. If `cmd/ailang/ops_default.go` imports the nested `github.com/sunholo-data/ailang/internal/ops/cli` module, `go mod tidy` immediately writes all 23 ops dependencies back into the root `go.mod` as `// indirect`, completely undoing M5.

Therefore M5 **cannot** keep the single-entry `./cmd/ailang` dual build:
- `cmd/ailang/` must lose `ops_default.go` and become unconditionally language-only (delegating ops commands to `ailang-ops`).
- The full `ailang-ops` `main` package must move **inside** the nested module (`internal/ops/cmd/ailang-ops/main.go`), which must duplicate or import the language CLI entry point (`cmd/ailang` → `internal/cli` refactor).

### 2.3 `go.work` + `replace` ergonomics and `go install ...@version` breakage
- `internal/ops/go.mod` imports ~47 language packages under `github.com/sunholo-data/ailang/internal/...` (legal across a nested module boundary per Go's `internal/` rule, V10).
- Keeping local development atomic requires a `replace github.com/sunholo-data/ailang => ../..` directive in `internal/ops/go.mod` plus a root `go.work`.
- Go refuses `go install github.com/sunholo-data/ailang/internal/ops/cmd/ailang-ops@vX.Y.Z` on any module containing a `replace` directive.
- `go.work` changes `go mod tidy`, `go list`, and IDE (`gopls`) behavior; scripts must remember `GOWORK=off` when tidying or verifying module isolation.

### 2.4 Breaks Google Cloud Buildpacks for `coordinator`
`cloudbuild-dev.yaml` and `cloudbuild-release.yaml` build the Cloud Run `coordinator` service using `gcr.io/k8s-skaffold/pack` with `GOOGLE_BUILDABLE=./cmd/ailang/`. Google's Go buildpack assumes a single root `go.mod` and does not seamlessly build a nested module with a parent `replace`. Doing M5 requires replacing the buildpack step in both Cloud Build pipelines with a custom `docker/Dockerfile.coordinator` and verifying dev + test + prod promotion parity.

### 2.5 Doubles every Go-aware CI, security, and linting pass
Standard Go tooling stops at nested `go.mod` boundaries (`go test ./...` at repo root will silently skip all 894 files under `internal/ops/`!). Every workflow and local command must become multi-module aware:
- `ci.yml` (`test`, `test-windows`, `lint`, `govulncheck`, `race-core`, `dependency-submission`, `checks`)
- `build.yml` (all 4 OS/arch test legs)
- `release.yml` (building `ailang` from root module and `ailang-ops` from `internal/ops` module)
- `codeql.yml` (autobuild across two modules)
- Coverage profile merging (`coverage/coverage.out` + SonarCloud upload)
- `make deps`, `make vet`, `make lint`, `make test`, `tools/simplicity_metrics.sh`, `scripts/gen_architecture_closure.sh`

---

## 3. When to Execute M5 (Trigger Conditions)

Re-open M5 when **any one** of these concrete triggers fires:

1. **Dependabot / `govulncheck` noise becomes recurring:** vulnerabilities in the 23 ops-only modules (`firestore`, `pubsub`, `firebase`, `envoy`, `spiffe`, `go-jose`, etc.) repeatedly page or block releases for language-only work even though `-tags ailang_lang` never links them.
2. **External Go embedding adoption grows:** external Go callers importing `github.com/sunholo-data/ailang/serveapi/protocol` or `internal/embed` (if promoted) report unwanted transitive GCP/Firebase dependencies in their `go.sum`.
3. **Private repo extraction (`sunholo-data/ailang-ops`, ADR-003 Phase 3):** if Holosun ApS decides to move `internal/ops/` into private `sunholo-data/ailang-ops`, the module split happens **automatically** with no `go.work` in the public repo. *(Note: cross-repo extraction has an additional prerequisite beyond M5 — Go forbids an unrelated module path from importing `github.com/sunholo-data/ailang/internal/*`, so the ~47 language packages `ops` currently imports must first be narrowed behind a curated public Go API surface.)*

---

## 4. How to Execute M5 When Triggered (Step-by-Step Runbook)

Because M0–M4 and M3b are already landed, every structural precondition for M5 is in place (`internal/ops/` is self-contained, `internal/clikit` holds the shared CLI types, and `cmd/ailang/ops_default.go` is the sole import edge).

### Step 1 — Extract `cmd/ailang`'s language runner into `internal/langcli` (or `internal/clikit`)
- Move `cmd/ailang`'s `main()` body (`main.go`, `commands.go`, `commands_groups.go`, `commands_language.go`, `commands_platform_lang.go`, `help.go`, `platform_init.go`, etc.) into an importable internal package (e.g., `internal/langcli`) exporting `Main(opts Options)`.
- `cmd/ailang/main.go` becomes a ~15-line `package main` calling `langcli.Main(...)` with **zero** imports of `internal/ops/*` (unconditionally language-only, with `ops_absent.go` delegation always active — the `ailang_lang` build tag is no longer needed for `cmd/ailang`).
- Move the ~30 `!ailang_lang` command-table / full-CLI tests (`cli_reference_test.go`, `commands_table_test.go`, `serve_api_mcp_surface_test.go`, etc.) into `internal/ops/cmd/ailang-ops/`.

### Step 2 — Create `internal/ops/cmd/ailang-ops/main.go`
- Thin ~30-line `package main` inside `internal/ops/` that calls `opscli.Register(...)` and `langcli.Main(...)`.
- Because `internal/ops` is a nested module under `github.com/sunholo-data/ailang`, Go's `internal/` visibility rule (V10) permits `internal/ops/cmd/ailang-ops` to import `github.com/sunholo-data/ailang/internal/langcli` without growing the public Go API.

### Step 3 — Create `internal/ops/go.mod` + `go.work`
```bash
# In internal/ops/go.mod:
#   module github.com/sunholo-data/ailang/internal/ops
#   go 1.26.12
#   require github.com/sunholo-data/ailang v0.0.0
#   replace github.com/sunholo-data/ailang => ../..

GOWORK=off go mod tidy
(cd internal/ops && GOWORK=off go mod tidy)
go work init . ./internal/ops
```
- Verify root `go.mod` `require` count drops from 99 to ≤ 76 and contains zero `cloud.google.com/go/{firestore,pubsub,run,secretmanager,storage}` or `firebase.google.com` lines.

### Step 4 — Update build paths & Cloud Build
- `make/build.mk`: `build-lang` builds `./cmd/ailang`; `build-ops` builds `(cd internal/ops && go build ... -o ../../bin/ailang-ops ./cmd/ailang-ops)`.
- `docker/Dockerfile.{dashboard,agent-base,mcp,executor-mcp}`: copy both `go.mod`/`go.sum` and `internal/ops/go.mod`/`internal/ops/go.sum` in the dependency layer; build `ailang-ops` from `./internal/ops/cmd/ailang-ops`.
- `cloudbuild-{dev,release}.yaml`: replace the `pack` buildpack `build-coordinator` step with a `docker/Dockerfile.coordinator` step building `./internal/ops/cmd/ailang-ops`.
- `.github/workflows/{build,release}.yml`: build `ailang` at repo root and `ailang-ops` inside `internal/ops/`.

### Step 5 — Wire dual-module CI & gates
- `ci.yml`: run `go test`, `go vet`, `golangci-lint`, and `govulncheck` in **both** `.` and `internal/ops/`, merging coverage profiles (`gocovmerge` or concatenating after stripping the header line) before `make check-coverage-threshold` and SonarCloud upload.
- `codeql.yml`: configure multi-module Go extraction or explicit build commands for both modules.
- `scripts/check_boundaries.sh` & `internal/diag/closure_test.go`: update `TestLanguageBinaryIsALeaf` to inspect plain `./cmd/ailang` (no tag needed) and add a root `go.mod` assertion that none of the 23 ops-only modules reappear.

### Reversal
Delete `internal/ops/go.mod`, `internal/ops/go.sum`, `go.work`, and `internal/ops/cmd/ailang-ops/`, restore `cmd/ailang/ops_default.go` (`//go:build !ailang_lang`), and run `go mod tidy`.

---

## 5. Verification Commands (Baseline Recorded 2026-12-21)

```bash
# Count root go.mod requires (99 on 4fa7da4be)
grep -cE '^\s+[a-z].* v[0-9]' go.mod

# List third-party modules exclusive to the full ops build (23 on 4fa7da4be)
comm -23 \
  <(go list -deps -f '{{if .Module}}{{.Module.Path}}{{end}}' ./cmd/ailang | sort -u) \
  <(go list -deps -tags ailang_lang -f '{{if .Module}}{{.Module.Path}}{{end}}' ./cmd/ailang | sort -u)
```
