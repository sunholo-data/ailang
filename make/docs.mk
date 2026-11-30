# =============================================================================
# DOCUMENTATION TARGETS
# =============================================================================

.PHONY: docs docs-install docs-serve docs-build docs-preview docs-clean docs-restart
.PHONY: sync-prompts sync-versions generate-llms-txt docs-env
.PHONY: doctor doc
.PHONY: check-doc-review test-check-doc-review docs-review-overdue check-doc-samples test-check-doc-samples check-limitation-probes test-check-limitation-probes check-planned-status test-check-planned-status

# Documentation generation
docs: sync-prompts sync-versions generate-llms-txt docs-env ## Generate all documentation
	@echo "$(GREEN)$(CHECKMARK) All documentation generated$(RESET)"

sync-prompts: ## Sync prompts/ to docs/docs/prompts/ (Docusaurus)
	@echo "Syncing prompts to docs..."
	@./docs/scripts/sync-prompts.sh

sync-versions: ## Sync version constants
	@echo "Syncing version constants..."
	@bash docs/scripts/generate-version-constants.sh

generate-llms-txt: ## Generate llms.txt
	@./tools/generate-llms-txt.sh

docs-env: ## Generate docs/docs/reference/env-vars.md from internal/config's Registry
	@go run ./tools/gen-env-docs docs/docs/reference/env-vars.md

# Docusaurus website
docs-install: ## Install Docusaurus dependencies
	@echo "Installing Docusaurus dependencies..."
	@cd docs && npm install

docs-serve: ## Start Docusaurus dev server (localhost:3000)
	@echo "Starting Docusaurus development server..."
	@echo "Website: http://localhost:3000/ailang/"
	@cd docs && npm start

docs-build: build-wasm ## Build Docusaurus production site
	@echo "Copying WASM assets to docs..."
	@mkdir -p docs/static/wasm docs/static/js docs/src/components
	@cp bin/ailang.wasm docs/static/wasm/
	@curl -sL -o docs/static/wasm/wasm_exec.js https://raw.githubusercontent.com/golang/go/go1.22.0/misc/wasm/wasm_exec.js
	@cp web/ailang-repl.js docs/static/js/
	@cp web/AilangRepl.jsx docs/src/components/
	@echo "Building Docusaurus site..."
	@cd docs && npm run build

docs-preview: docs docs-build ## Build and serve production site
	@echo "Serving production build..."
	@cd docs && npm run serve

docs-clean: ## Clear Docusaurus cache
	@echo "Cleaning Docusaurus cache..."
	@cd docs && npm run clear
	@rm -rf docs/build docs/.docusaurus

docs-restart: docs-clean ## Clear cache and restart dev server
	@echo "Restarting Docusaurus..."
	@cd docs && npm start

# Developer documentation
doctor: build ## Run builtin registry validation
	@echo "Running builtin registry validation..."
	@AILANG_BUILTINS_REGISTRY=1 $(BUILD_DIR)/$(BINARY) doctor builtins

doc: ## Show Go package documentation
	@if [ -z "$(PKG)" ]; then \
		echo "Usage: make doc PKG=<package>"; \
		echo ""; \
		echo "Examples:"; \
		echo "  make doc PKG=internal/parser"; \
		echo "  make doc PKG=internal/types"; \
		echo "  make doc PKG=internal/eval"; \
		echo ""; \
		echo "Common packages:"; \
		echo "  internal/testing    - Test collection and property-based testing"; \
		echo "  internal/elaborate  - Surface AST to Core AST elaboration"; \
		echo "  internal/types      - Type system and type checking"; \
		echo "  internal/parser     - Parser (see docs/guides/parser_development.md)"; \
		echo "  internal/eval       - Core AST evaluator"; \
		echo "  internal/builtins   - Builtin function registry"; \
		exit 1; \
	fi
	@go doc -all github.com/sunholo-data/ailang/$(PKG)

# Review dates: every published page carries `reviewBy:` frontmatter (see
# .claude/rules/docs-review.md). An overdue or undated page only WARNS -- it arrives
# by the calendar, not by the PR under test, so it must not redden an unrelated PR.
# A malformed date fails: that is a typo the PR itself made.
DOC_REVIEW_ARGS ?=
check-doc-review: ## Warn on overdue/undated docs pages; fail on malformed reviewBy dates (CI gate)
	@bash scripts/check_doc_review.sh $(DOC_REVIEW_ARGS)

test-check-doc-review: ## Run the doc-review gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_doc_review.sh
	@/bin/bash -n scripts/check_doc_review.sh

docs-review-overdue: ## List overdue docs pages, oldest due first (docs mission backlog)
	@bash scripts/check_doc_review.sh --list-overdue

# Doc-sample gate (M-V1-DOCS-FOR-1-0 §A, ROADMAP D-67 ruling 7): every fenced AILANG
# block on the site, in README.md, docs/LIMITATIONS.md and the active teaching prompt
# must pass `ailang check` or be tagged (parse / sketch / repl / error=CODE /
# file=path.ail; grammar in .claude/rules/docs-review.md). Known failures are listed in
# the shrink-only scripts/doc_samples_baseline.txt. The binary is ALWAYS one built
# from this checkout: unset DOC_SAMPLES_AILANG builds bin/ailang first; CI passes the
# binary its `make install` step just built. Never the developer's installed ailang.
DOC_SAMPLES_AILANG ?=
DOC_SAMPLES_ARGS ?=
ifeq ($(strip $(DOC_SAMPLES_AILANG)),)
check-doc-samples test-check-doc-samples: build
DOC_SAMPLES_BIN = $(CURDIR)/$(BUILD_DIR)/$(BINARY)
else
DOC_SAMPLES_BIN = $(abspath $(DOC_SAMPLES_AILANG))
endif

check-doc-samples: ## Every AILANG block in the docs passes `ailang check` or is tagged; baseline only shrinks (CI gate)
	@go run ./tools/docsamples -ailang "$(DOC_SAMPLES_BIN)" $(DOC_SAMPLES_ARGS)

test-check-doc-samples: ## Run the doc-sample gate's own control tests against this commit's binary
	@DOCSAMPLES_AILANG="$(DOC_SAMPLES_BIN)" go test -count=1 ./tools/docsamples/

# Limitation probes: every row in docs/LIMITATIONS.md and docs/docs/reference/limitations.md
# is backed by a probe in docs/limitation_probes/ that must still REPRODUCE the limitation,
# or by a reasoned line in docs/limitation_probes/UNPROBED.txt. When a fix lifts a
# limitation, this goes red until both pages (and the probe) are updated. Verify probes
# need z3. Like the doc-sample gate, it runs the binary built from this checkout.
LIMITATION_PROBES_AILANG ?=
LIMITATION_PROBES_ARGS ?=
ifeq ($(strip $(LIMITATION_PROBES_AILANG)),)
check-limitation-probes: build
LIMITATION_PROBES_BIN = $(CURDIR)/$(BUILD_DIR)/$(BINARY)
else
LIMITATION_PROBES_BIN = $(abspath $(LIMITATION_PROBES_AILANG))
endif

check-limitation-probes: ## Every documented limitation still reproduces (probe) or is listed unprobed with a reason (CI gate)
	@/bin/bash scripts/check_limitation_probes.sh --ailang "$(LIMITATION_PROBES_BIN)" $(LIMITATION_PROBES_ARGS)

test-check-limitation-probes: ## Run the limitation-probe gate's own self-test (bash 3.2, fake ailang)
	@/bin/bash scripts/test_check_limitation_probes.sh
	@/bin/bash -n scripts/check_limitation_probes.sh

# Planned-status: a design doc whose header says Implemented / RESOLVED / SUPERSEDED must
# not sit in design_docs/planned/ (the public roadmap is generated from that directory).
PLANNED_STATUS_ARGS ?=
check-planned-status: ## No finished (Implemented/RESOLVED/SUPERSEDED) design doc left in design_docs/planned/ (CI gate)
	@/bin/bash scripts/check_planned_status.sh $(PLANNED_STATUS_ARGS)

test-check-planned-status: ## Run the planned-status gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_planned_status.sh
	@/bin/bash -n scripts/check_planned_status.sh
