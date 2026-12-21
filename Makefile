# =============================================================================
# AILANG MAKEFILE
# =============================================================================
#
# Run 'make' or 'make help' to see available targets organized by category.
# Run 'make help-<category>' for detailed help on specific categories.
#
# Categories:
#   build     - Building and installing
#   test      - Testing
#   coverage  - Code coverage
#   eval      - Benchmarks & evaluation
#   docs      - Documentation
#   services  - Server & coordinator
#   examples  - Example verification
#   health    - Code quality & organization
#   claude    - Claude CLI integration
#   ci        - CI/CD targets
#
# =============================================================================

# Configuration
BINARY := ailang
BINARY_OPS := ailang-ops
BUILD_DIR := bin

# Version from git
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.1.0-dev")
COMMIT := $(shell git rev-parse HEAD 2>/dev/null || echo "unknown")
BUILD_TIME := $(shell date -u '+%Y-%m-%d_%H:%M:%S')

# Go commands
GOCMD := go
GOBUILD := $(GOCMD) build
GOCLEAN := $(GOCMD) clean
GOTEST := $(GOCMD) test
GOGET := $(GOCMD) get
GOMOD := $(GOCMD) mod
GOFMT := $(GOCMD) fmt
GOVET := $(GOCMD) vet

# Build flags
LDFLAGS := -ldflags "-X github.com/sunholo-data/ailang/internal/version.Version=$(VERSION) -X github.com/sunholo-data/ailang/internal/version.Commit=$(COMMIT) -X github.com/sunholo-data/ailang/internal/version.BuildTime=$(BUILD_TIME)"

# Colors and symbols (for pretty output)
GREEN := \033[0;32m
RED := \033[0;31m
YELLOW := \033[0;33m
CYAN := \033[0;36m
BOLD := \033[1m
RESET := \033[0m
CHECKMARK := ✓
CROSS := ✗
WARNING := ⚠️
ARROW := →
LINE := ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

# Export for sub-Makefiles
export BINARY BINARY_OPS BUILD_DIR VERSION COMMIT BUILD_TIME
export GOCMD GOBUILD GOCLEAN GOTEST GOGET GOMOD GOFMT GOVET LDFLAGS
export GREEN RED YELLOW CYAN BOLD RESET CHECKMARK CROSS WARNING ARROW LINE

# =============================================================================
# INCLUDE SUB-MAKEFILES
# =============================================================================

include make/build.mk
include make/test.mk
include make/coverage.mk
include make/eval.mk
include make/docs.mk
include make/services.mk
include make/examples.mk
include make/code-health.mk
include make/claude.mk
include make/ci.mk
include make/coord.mk
include make/downstream.mk

# =============================================================================
# HELP SYSTEM
# =============================================================================

.PHONY: help help-build help-test help-coverage help-eval help-docs help-services
.PHONY: help-examples help-health help-claude help-ci help-release

# Default help - show categories
help: ## Show this help
	@echo ""
	@echo "$(BOLD)AILANG Makefile$(RESET) - $(VERSION)"
	@echo "$(LINE)"
	@echo ""
	@echo "$(BOLD)Quick Start:$(RESET)"
	@echo "  make build          Build ailang binary"
	@echo "  make install        Install to PATH"
	@echo "  make test           Run all tests"
	@echo "  make repl           Start REPL"
	@echo ""
	@echo "$(BOLD)Categories:$(RESET) (use 'make help-<category>' for details)"
	@echo ""
	@echo "  $(CYAN)build$(RESET)      Building, installing, dependencies"
	@echo "  $(CYAN)test$(RESET)       Unit tests, integration tests, fuzzing"
	@echo "  $(CYAN)coverage$(RESET)   Code coverage reports and gates"
	@echo "  $(CYAN)eval$(RESET)       AI benchmarks and evaluation"
	@echo "  $(CYAN)docs$(RESET)       Documentation, website, package docs"
	@echo "  $(CYAN)services$(RESET)   Server, coordinator, REPL"
	@echo "  $(CYAN)examples$(RESET)   Example verification and README updates"
	@echo "  $(CYAN)health$(RESET)     Code quality, linting, file sizes"
	@echo "  $(CYAN)claude$(RESET)     Claude CLI integration"
	@echo "  $(CYAN)ci$(RESET)         CI/CD targets"
	@echo ""
	@echo "$(BOLD)All Targets:$(RESET) (sorted alphabetically)"
	@echo ""
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-build: ## Show build targets
	@echo ""
	@echo "$(BOLD)Build & Install Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/build.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-test: ## Show test targets
	@echo ""
	@echo "$(BOLD)Testing Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/test.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-coverage: ## Show coverage targets
	@echo ""
	@echo "$(BOLD)Coverage Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/coverage.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-eval: ## Show evaluation targets
	@echo ""
	@echo "$(BOLD)Evaluation & Benchmark Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/eval.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-docs: ## Show documentation targets
	@echo ""
	@echo "$(BOLD)Documentation Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/docs.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-services: ## Show service targets
	@echo ""
	@echo "$(BOLD)Service Management Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/services.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-examples: ## Show example targets
	@echo ""
	@echo "$(BOLD)Example Verification Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/examples.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-health: ## Show code health targets
	@echo ""
	@echo "$(BOLD)Code Health & Quality Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/code-health.mk make/downstream.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-claude: ## Show Claude CLI targets
	@echo ""
	@echo "$(BOLD)Claude CLI Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/claude.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-ci: ## Show CI targets
	@echo ""
	@echo "$(BOLD)CI/CD Targets$(RESET)"
	@echo "$(LINE)"
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' make/ci.mk | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  $(CYAN)%-24s$(RESET) %s\n", $$1, $$2}'

help-release: ## Show release workflow
	@echo ""
	@echo "$(BOLD)Release Workflow$(RESET)"
	@echo "$(LINE)"
	@echo ""
	@echo "$(BOLD)Step 1:$(RESET) Run baseline evaluation"
	@echo "  make eval-baseline EVAL_VERSION=v0.X.Y              # 3 dev models (~\$$0.22)"
	@echo "  make eval-baseline EVAL_VERSION=v0.X.Y FULL=true    # All 6 models (~\$$1.50)"
	@echo ""
	@echo "$(BOLD)Step 2:$(RESET) Update website dashboard"
	@echo "  ailang eval-report eval_results/baselines/v0.X.Y v0.X.Y --format=json"
	@echo ""
	@echo "$(BOLD)Step 3:$(RESET) Clear Docusaurus cache and restart"
	@echo "  make docs-restart"
	@echo ""
	@echo "$(BOLD)Using Skills:$(RESET) (recommended)"
	@echo "  - Use 'release-manager' skill for full release workflow"
	@echo "  - Use 'post-release' skill to update dashboard"
	@echo ""

# =============================================================================
# MICRO-RAG (μRAG) CORPUS INDEXER
# =============================================================================

## brain-index-syntax: Index AILANG syntax/builtins/examples into the brain (additive, idempotent)
brain-index-syntax: build
	@echo "$(BOLD)Indexing μRAG corpora (active prompt resolved at runtime)...$(RESET)"
	@AILANG_BIN=./bin/ailang ./tools/index_ailang_syntax.sh

## brain-index-syntax-reset: Drop and rebuild the μRAG namespaces (used at release time)
brain-index-syntax-reset: build
	@echo "$(BOLD)Resetting and rebuilding μRAG corpora...$(RESET)"
	@AILANG_BIN=./bin/ailang ./tools/index_ailang_syntax.sh --reset

# =============================================================================
# AGENT MCP SERVER (M-AGENT-MCP)
# =============================================================================

## snapshot: Build the MCP snapshot tree from current repo state (M2)
snapshot: bin/build-snapshot
	@./bin/build-snapshot --repo . --out build/snapshot

## verify-mcp-tools: Type-check every AILANG file under mcp_tools/ and executor_tools/ (both ship in the executor-mcp image)
verify-mcp-tools: build
	@echo "$(BOLD)Verifying mcp_tools/ and executor_tools/...$(RESET)"
	@FAIL=0; for f in mcp_tools/*.ail executor_tools/*.ail; do \
		AILANG_RELAX_MODULES=1 ./bin/ailang check $$f > /dev/null 2>&1 \
			&& echo "  ✓ $$f" \
			|| { echo "  ✗ $$f"; FAIL=1; }; \
	done; \
	if [ $$FAIL -ne 0 ]; then \
		echo "$(BOLD)mcp_tools/ + executor_tools/ verification FAILED$(RESET)"; exit 1; \
	fi
	@echo "$(BOLD)✓ All mcp_tools/ + executor_tools/ AILANG modules type-check$(RESET)"

## test-feedback-integration: Run integration tests for submit_feedback against test env Firestore (M-PKG-FEEDBACK-LOOP M1)
test-feedback-integration:
	@echo "$(BOLD)Running submit_feedback integration tests against ailang-multivac-test...$(RESET)"
	@AILANG_STORAGE=gcp AILANG_CLOUD_PROJECT=ailang-multivac-test AILANG_TOPIC_PREFIX=ailang-test \
		go test -tags integration -count=1 -v ./internal/ops/feedback/

## verify-install-guide: Drift-check install_guide_overrides.json against canonical sources (M-AGENT-MCP-ONBOARDING M2)
verify-install-guide:
	@echo "$(BOLD)Verifying install_guide_overrides.json against canonical sources...$(RESET)"
	@OVERRIDES=tools/build-snapshot/install_guide_overrides.json; \
	GETTING_STARTED=docs/docs/guides/getting-started.mdx; \
	BOOTSTRAP_README=../ailang_bootstrap/README.md; \
	FAIL=0; \
	for cmd in "/plugin marketplace add sunholo-data/ailang_bootstrap" "gemini extensions install" "codex plugin add"; do \
		if ! grep -q -F "$$cmd" $$OVERRIDES 2>/dev/null; then \
			echo "  ✗ override missing: $$cmd"; FAIL=1; \
		else \
			echo "  ✓ override present: $$cmd"; \
		fi; \
	done; \
	if [ -f "$$GETTING_STARTED" ]; then \
		for cmd in "/plugin marketplace add" "gemini extensions install" "codex plugin add"; do \
			if grep -q -F "$$cmd" $$GETTING_STARTED && ! grep -q -F "$$cmd" $$OVERRIDES; then \
				echo "  ✗ canonical $$GETTING_STARTED has '$$cmd' but overrides do not"; FAIL=1; \
			fi; \
		done; \
	else \
		echo "  ⚠ canonical $$GETTING_STARTED missing (skipping that diff)"; \
	fi; \
	if [ $$FAIL -ne 0 ]; then \
		echo "$(BOLD)install_guide drift detected — update install_guide_overrides.json$(RESET)"; exit 1; \
	fi
	@echo "$(BOLD)✓ install_guide_overrides.json is in sync with canonical sources$(RESET)"

## error-codes: Generate dist/error_codes.json — machine-readable registry of all AILANG error codes
error-codes:
	@echo "$(BOLD)Generating dist/error_codes.json...$(RESET)"
	@mkdir -p dist
	@go run ./tools/gen-error-codes/ internal/errors/codes.go dist/error_codes.json
	@echo "$(GREEN)✓ dist/error_codes.json generated$(RESET)"

## vscode-extension-bundle: Rebuild the AILANG VS Code extension bundle (extension.js)
##                          embedded into the ailang binary. Run after editing
##                          tools/vscode-extension-build/extension-src.js or bumping
##                          its vscode-languageclient dependency.
vscode-extension-bundle:
	@echo "$(BOLD)Bundling AILANG VS Code extension...$(RESET)"
	@bash tools/vscode-extension-build/bundle.sh
	@echo "$(GREEN)✓ cmd/ailang/editor_assets/vscode/extension.js updated$(RESET)"
	@echo "  Remember to re-run 'make install' so the new bundle is embedded in your local ailang binary."

## bin/build-snapshot: Build the snapshot tool
bin/build-snapshot: tools/build-snapshot/main.go
	@echo "$(BOLD)Building build-snapshot tool...$(RESET)"
	@go build -o bin/build-snapshot ./tools/build-snapshot/

## bin/verify-model-pricing: Build the model-pricing drift checker
bin/verify-model-pricing: tools/verify-model-pricing/main.go
	@go build -o bin/verify-model-pricing ./tools/verify-model-pricing/

## verify-model-pricing: Drift-check models.yml openrouter pricing against the live OpenRouter API
##
## Deliberately NOT in `make ci`: it needs the network and a third party's uptime,
## and a CI job that goes red because someone else's API is down teaches people to
## ignore it. The offline half of this gate IS in CI —
## TestModels_OpenRouterPricingIsSlugConsistent.
##
## The binary exits 1 = a row drifted, 2 = the check could not run (network/API/yml).
## Those are different answers and "could not run" must never be read as a pass.
## GNU make normalises ANY recipe failure to its own exit 2, so that distinction
## survives only in the printed message here — a script that needs to branch on it
## must call ./bin/verify-model-pricing directly, not this target.
## Pass STRICT=1 to also fail when a slug no longer resolves on the API.
verify-model-pricing: bin/verify-model-pricing ## Drift-check models.yml openrouter pricing vs the live OpenRouter API (needs network)
	@echo "$(BOLD)Drift-checking models.yml against the live OpenRouter catalogue...$(RESET)"
	@./bin/verify-model-pricing $(if $(STRICT),--strict,) || { \
		rc=$$?; \
		if [ $$rc -eq 2 ]; then \
			echo "$(BOLD)⚠ pricing check could NOT RUN (exit 2) — this is not a pass$(RESET)"; \
		else \
			echo "$(BOLD)✗ pricing drift detected — correct models.yml; do NOT re-bank historical results$(RESET)"; \
		fi; \
		exit $$rc; \
	}

## install-agy: Install the pinned, SHA512-verified Antigravity CLI (agy) to ~/.local/bin (no shell rc edits)
install-agy:
	@tools/agy/install.sh

## agy-signin: Sign the agy executor's subscription route in (attended, once per machine), then verify it
agy-signin:
	@tools/agy/signin.sh

## agy-check: Verify the agy pin and the subscription sign-in without prompting
agy-check:
	@tools/agy/install.sh --check && tools/agy/signin.sh --verify

## install-notify-daemon: Install the macOS notification daemon under launchd (env=ENV, default prod)
install-notify-daemon: build
	@echo "$(BOLD)Installing ailang notify daemon (env=$${ENV:-prod})...$(RESET)"
	@./bin/ailang daemon install --env $${ENV:-prod} --binary $$(pwd)/bin/ailang
	@echo "$(BOLD)✓ Daemon installed. Status:$(RESET)"
	@./bin/ailang daemon status

## uninstall-notify-daemon: Remove the macOS notification daemon
uninstall-notify-daemon: build
	@./bin/ailang daemon uninstall

## smoke-notify-daemon: End-to-end smoke test against ailang-multivac-dev
smoke-notify-daemon: build
	@./scripts/smoke-notify-daemon.sh

## mcp-local: Run the MCP server locally against the build/snapshot/ directory
mcp-local: build snapshot
	@echo "$(BOLD)Starting MCP server on http://localhost:8080/mcp/ ...$(RESET)"
	@MCP_SNAPSHOT_DIR=$$(pwd)/build/snapshot AILANG_RELAX_MODULES=1 \
		./bin/ailang serve-api --mcp-http --routes-only \
		--caps FS,Env,Net --port 8080 ./mcp_tools/

# =============================================================================
# DEFAULT TARGET
# =============================================================================

.DEFAULT_GOAL := help

## pi-assets: sync .pi/extensions → internal/ops/cli/pi_assets (embed source; commit both)
pi-assets:
	@mkdir -p internal/ops/cli/pi_assets
	@find internal/ops/cli/pi_assets -mindepth 1 -maxdepth 1 -type f \( -name '*.ts' -o -name 'README.md' \) -delete
	@for f in .pi/extensions/*.ts .pi/extensions/README.md; do \
		[ -f "$$f" ] && cp "$$f" internal/ops/cli/pi_assets/ || true; \
	done
	@mkdir -p internal/ops/executor/pi/profile_assets
	@cp .pi/extensions/ailang-exec.ts .pi/extensions/ailang-lsp-lite.ts .pi/extensions/examples-search.ts internal/ops/executor/pi/profile_assets/
	@cp tools/pi-extensions/eval-shell-guard.ts tools/pi-extensions/maintenance-fence.ts tools/pi-extensions/maintenance-sandbox.mjs internal/ops/executor/pi/profile_assets/
	@echo "pi_assets synced from .pi/extensions (+ the ailang_only extensions into internal/ops/executor/pi/profile_assets)"

## verify-pi-assets: drift-check embedded pi assets against .pi/extensions (M-DX-PI-HARNESS Distribution v2)
verify-pi-assets: verify-maintenance-assets
	@diff -rq -x '.*' .pi/extensions internal/ops/cli/pi_assets 2>/dev/null || \
		{ echo "DRIFT: internal/ops/cli/pi_assets is stale vs .pi/extensions — run 'make pi-assets'"; exit 1; }
	@for f in ailang-exec.ts ailang-lsp-lite.ts examples-search.ts; do cmp -s .pi/extensions/$$f internal/ops/executor/pi/profile_assets/$$f || \
		{ echo "DRIFT: internal/ops/executor/pi/profile_assets/$$f is stale vs .pi/extensions — run 'make pi-assets'"; exit 1; }; done
	@cmp -s tools/pi-extensions/eval-shell-guard.ts internal/ops/executor/pi/profile_assets/eval-shell-guard.ts || \
		{ echo "DRIFT: internal/ops/executor/pi/profile_assets/eval-shell-guard.ts is stale vs tools/pi-extensions — run 'make pi-assets'"; exit 1; }

# Maintenance containment assets are trusted controller code, not workspace discovery.
verify-maintenance-assets:
	@for f in maintenance-fence.ts maintenance-sandbox.mjs; do cmp -s tools/pi-extensions/$$f internal/ops/executor/pi/profile_assets/$$f || \
		{ echo "DRIFT: maintenance containment asset $$f — run make pi-assets"; exit 1; }; done
