# =============================================================================
# CODE HEALTH & ORGANIZATION TARGETS
# =============================================================================

.PHONY: worktree-sweep worktree-sweep-apply check-file-sizes test-check-file-sizes report-file-sizes codebase-health largest-files check-pi-wire-budget check-prompt-freeze check-prompt-commands check-referenced-paths check-architecture-closure gen-architecture-closure simplicity-metrics simplicity-metrics-fast simplicity-audit simplicity-audit-fast verify-gap-map perf-sweep perf-sweep-quick perf-sweep-control docs-cli check-cli-docs
.PHONY: fmt fmt-check fmt-check-ail shellcheck-autopush vet lint install-lint install-hooks

check-referenced-paths: ## Check that referenced tools/scripts paths exist and are tracked
	@bash scripts/check_referenced_paths.sh

# Code formatting
fmt: ## Format all Go code
	@echo "Formatting code..."
	$(GOFMT) ./...
	@echo "Code formatted"

fmt-check: ## Check code formatting (CI gate)
	@echo "Checking code formatting..."
	@err_file=$$(mktemp "$$PWD/.tmp-fmt-check.XXXXXX") || exit 1; \
	trap 'rm -f "$$err_file"' EXIT HUP INT TERM; \
	output=$$(gofmt -l . 2>"$$err_file"); rc=$$?; \
	if [ "$$rc" -ne 0 ]; then \
		cat "$$err_file"; \
		echo "$(RED)$(CROSS) gofmt failed; fix invalid Go syntax before formatting$(RESET)"; \
		exit 1; \
	fi; \
	if [ -n "$$output" ]; then \
		echo "$(RED)$(CROSS) Go code is not formatted. Run 'make fmt'$(RESET)"; \
		printf '%s\n' "$$output"; \
		exit 1; \
	fi
	@echo "$(GREEN)$(CHECKMARK) Code formatting check passed$(RESET)"

AUTOPUSH_SHELL_SCRIPTS := scripts/hooks/push_dev_on_stop.sh scripts/hooks/test_push_dev_on_stop.sh scripts/hooks/pre-push scripts/hooks/test_pre_push.sh

shellcheck-autopush: ## ShellCheck the production auto-push hook and its harness
	@if ! command -v shellcheck >/dev/null 2>&1; then \
		echo "$(RED)$(CROSS) shellcheck is required for the auto-push integrity gate$(RESET)"; \
		exit 1; \
	fi
	@shellcheck $(AUTOPUSH_SHELL_SCRIPTS)

# AILANG canonical-form drift check (opt-in, standalone — NOT wired into `make ci`).
# Reports `.ail` files under examples/ and std/ that are not in `ailang fmt`
# canonical form. Exits 1 and lists the drifted paths on drift, 0 when canonical.
# `ailang fmt --check` itself prints each non-canonical path and exits 1 on drift.
#
# ENUMERATOR DISCIPLINE (fixed 2026-08-25, iteration 277; filed by iteration 187):
# this target scanned a `stdlib/` directory that has NEVER existed in this repo,
# and `2>/dev/null` swallowed find's complaint, so 46 of std/'s .ail files were
# invisible to it (404 enumerated vs 450 real). A missing root now FAILS LOUDLY
# rather than silently narrowing the scope, and an empty enumeration is an
# instrument failure rather than a green checkmark.
FMT_AIL_ROOTS := examples std

fmt-check-ail: ## Report ailang fmt drift over examples/ + std/ (opt-in; not in CI)
	@echo "Checking AILANG canonical form ($(FMT_AIL_ROOTS))..."
	@for d in $(FMT_AIL_ROOTS); do \
		if [ ! -d "$$d" ]; then \
			echo "$(RED)$(CROSS) fmt-check-ail: root '$$d' does not exist - enumerator is broken, not clean$(RESET)"; \
			exit 2; \
		fi; \
	done; \
	files=$$(find $(FMT_AIL_ROOTS) -name '*.ail'); \
	if [ -z "$$files" ]; then \
		echo "$(RED)$(CROSS) fmt-check-ail: enumerated ZERO .ail files under $(FMT_AIL_ROOTS) - instrument failure, not a pass$(RESET)"; \
		exit 2; \
	fi; \
	echo "  enumerated $$(printf '%s\n' "$$files" | wc -l | tr -d ' ') .ail files under $(FMT_AIL_ROOTS)"; \
	if ailang fmt --check $$files; then \
		echo "$(GREEN)$(CHECKMARK) All .ail files are canonical$(RESET)"; \
	else \
		echo "$(RED)$(CROSS) AILANG drift above. Run 'ailang fmt --write <file>' to canonicalize.$(RESET)"; \
		exit 1; \
	fi

# Go vet
vet: prepare-embed ## Run go vet
	@echo "Running go vet..."
	$(GOVET) $(shell go list ./... | grep -v examples/agents)
	@echo "Vet complete"

# Linting
GOLANGCI_LINT_VERSION := v2.11.4
install-lint: ## Install/upgrade golangci-lint (auto-reinstalls when its build-Go is older than go.mod)
	@echo "Ensuring golangci-lint $(GOLANGCI_LINT_VERSION) (built with go$$(go env GOVERSION | sed 's/^go//') or newer)..."
	@PROJECT_GO=$$(awk '/^go /{print $$2; exit}' go.mod); \
	NEED_INSTALL=1; \
	if command -v golangci-lint >/dev/null 2>&1; then \
		INSTALLED_VER=$$(golangci-lint --version 2>/dev/null | grep -oE 'version [^ ]+' | awk '{print $$2}'); \
		BUILD_GO=$$(golangci-lint --version 2>/dev/null | grep -oE 'go[0-9]+\.[0-9]+(\.[0-9]+)?' | head -1 | sed 's/^go//'); \
		if [ "v$$INSTALLED_VER" = "$(GOLANGCI_LINT_VERSION)" ] && \
		   [ "$$(printf '%s\n%s' "$$BUILD_GO" "$$PROJECT_GO" | sort -V | head -1)" = "$$PROJECT_GO" ]; then \
			echo "golangci-lint $(GOLANGCI_LINT_VERSION) (built with go$$BUILD_GO) already installed"; \
			NEED_INSTALL=0; \
		else \
			echo "Reinstalling: have v$$INSTALLED_VER/go$$BUILD_GO, need $(GOLANGCI_LINT_VERSION) with go>=$$PROJECT_GO"; \
		fi; \
	fi; \
	if [ "$$NEED_INSTALL" = "1" ]; then \
		go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
	fi

lint: prepare-embed ## Run linter (bug detectors only)
	@echo "Running linter..."
	@which golangci-lint > /dev/null || (echo "golangci-lint not found. Run 'make install-lint'" && exit 1)
# Each check-code grep below mirrors a disable in .golangci.yml as belt-and-braces filtering.
# The unused linter remains enabled and deliberately unfiltered so its findings can fail this gate.
# The ^\t and ^[[:space:]]*\^ greps remove golangci-lint source-context lines, not findings.
	@LINT_RAW=$$(mktemp "$${TMPDIR:-/tmp}/ailang-lint-raw.XXXXXX") || exit 1; \
		LINT_OUT=""; \
		trap 'rm -f "$$LINT_RAW" "$$LINT_OUT"' EXIT; \
		LINT_OUT=$$(mktemp "$${TMPDIR:-/tmp}/ailang-lint-out.XXXXXX") || exit 1; \
		golangci-lint run ./cmd/... ./internal/... ./serveapi/... > "$$LINT_RAW" 2>&1; \
		LINT_RC=$$?; \
		if grep -qE "can't load config|the Go language version" "$$LINT_RAW"; then \
			echo "$(RED)$(CROSS) golangci-lint config/toolchain error — run 'make install-lint':$(RESET)"; \
			cat "$$LINT_RAW"; \
			exit 1; \
		fi; \
		grep -v "(related information)" "$$LINT_RAW" | \
			grep -v "QF[0-9]" | \
			grep -v "ST[0-9]" | \
			grep -v "SA1019:" | \
			grep -v "SA9003:" | \
			grep -v "SA5011:" | \
			grep -v "SA5012:" | \
			grep -v "^\t" | \
			grep -v "^[[:space:]]*\^" | \
			tee "$$LINT_OUT"; \
		if grep -qE "^(internal|cmd|serveapi)" "$$LINT_OUT"; then \
			echo "$(RED)$(CROSS) Lint errors found$(RESET)"; \
			exit 1; \
		fi; \
		if [ $$LINT_RC -ne 0 ] && [ $$LINT_RC -ne 1 ]; then \
			echo "$(RED)$(CROSS) golangci-lint exited with unexpected code $$LINT_RC$(RESET)"; \
			exit $$LINT_RC; \
		fi
	@echo "$(GREEN)$(CHECKMARK) Lint complete (no bugs detected)$(RESET)"

# Guard against reintroducing surface-local zero-arg workarounds.
# M-ZERO-ARG-SURFACES (v0.22.0) lifted the unit-injection into
# internal/eval/eval_evaluator.go:CallFunction. Surface packages (apiserver, repl,
# runtime) MUST NOT carry their own retry-on-error or local injection. If this
# guard fires, the systemic fix has been bypassed — find the offending workaround
# and route the call through CallFunction instead.
check-no-zero-arg-workarounds: ## Forbid surface-local zero-arg unit-injection workarounds
	@echo "Checking for surface-local zero-arg workarounds..."
	@FOUND=0; \
	for dir in internal/apiserver internal/repl internal/runtime; do \
		if grep -rn "expects 1 arguments, got 0" $$dir 2>/dev/null; then \
			echo "$(RED)$(CROSS) $$dir contains a zero-arg workaround — use eval.CallFunction instead$(RESET)"; \
			FOUND=1; \
		fi; \
	done; \
	if [ $$FOUND -eq 1 ]; then \
		echo "$(YELLOW)$(WARNING) See design_docs/planned/v0_22_0/m-zero-arg-invocation-surfaces.md$(RESET)"; \
		exit 1; \
	else \
		echo "$(GREEN)$(CHECKMARK) No surface-local zero-arg workarounds found$(RESET)"; \
	fi

# File size checks (AI-friendly codebase; widened across all first-party Go dirs, #584)
check-file-sizes: ## Check for files >800 lines (CI gate)
	@echo "Checking for files >800 lines..."
	@bash scripts/check_file_sizes.sh

test-check-file-sizes: ## Run the file-size gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_file_sizes.sh
	@/bin/bash -n scripts/check_file_sizes.sh

check-boundaries: ## Check architecture layer boundaries (CI gate)
	@bash scripts/check_boundaries.sh

test-check-boundaries: ## Run the boundary gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_boundaries.sh
	@/bin/bash -n scripts/check_boundaries.sh

check-no-fma: ## Refuse fused multiply-add in runtime float code — cross-arch determinism (CI gate, #1465)
	@bash scripts/check_no_fma.sh

check-git-exec: ## Refuse bare-name git exec sites outside internal/gitexec (CI gate)
	@bash scripts/check_git_exec.sh

test-check-git-exec: ## Run the git-exec gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_git_exec.sh
	@/bin/bash -n scripts/check_git_exec.sh
	@go test ./tools/check-git-exec/... -count=1

check-protocol-closure: ## Check serveapi protocol/facade build closures (CI gate)
	@/bin/bash scripts/check_protocol_closure.sh

check-tmpfile-hygiene: ## Refuse fixed /tmp paths in make recipes (CI gate)
	@/bin/bash scripts/check_tmpfile_hygiene.sh

test-check-tmpfile-hygiene: ## Run the tmpfile-hygiene gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_tmpfile_hygiene.sh
	@/bin/bash -n scripts/check_tmpfile_hygiene.sh

check-home-isolation: ## Refuse bare HOME overrides outside internal/testutil (CI gate)
	@/bin/bash scripts/check_home_isolation.sh

test-check-home-isolation: ## Run the home-isolation gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_home_isolation.sh
	@/bin/bash -n scripts/check_home_isolation.sh

check-no-personal-email: ## Refuse a personal email in the loop-written surface (CI gate)
	@/bin/bash scripts/check_no_personal_email.sh

test-check-no-personal-email: ## Run the personal-email gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_no_personal_email.sh
	@/bin/bash -n scripts/check_no_personal_email.sh

check-changelog: ## Check root CHANGELOG.md stays an index, not a changelog (CI gate)
	@bash scripts/check_changelog.sh

AUTOCLOSE_ARGS ?= --commits origin/dev..HEAD
check-autoclose: ## Refuse issue-closing phrases in docs-only commit/PR records (CI gate)
	@bash scripts/check_autoclose.sh $(AUTOCLOSE_ARGS)

check-skills: ## Check .claude/skills/*/SKILL.md have name+description frontmatter (CI gate)
	@bash scripts/check_skills.sh

check-context-docs: ## Check CLAUDE.md/rules/skills respect progressive disclosure (CI gate)
	@bash scripts/check_context_docs.sh

test-check-context-docs: ## Run the context-doc gate's own self-test (bash 3.2)
	@/bin/bash scripts/test_check_context_docs.sh
	@/bin/bash -n scripts/check_context_docs.sh

check-prompt-freeze: ## Check prompt registry integrity (all entries) + frozen immutability (CI gate)
	@go run ./cmd/ailang prompt freeze --check

# The freeze gate above pins each prompt's SHA256 — it proves the FILE has not
# changed, and is structurally blind to the BINARY changing underneath it.
# M-V1-SIMPLIFY-S5 M3 deleted eight `observatory` subcommands and freeze stayed
# green while `ailang devtools-prompt` went on teaching all eight. This gate
# pins the prompt's TRUTH: every route it teaches must be one the binary takes.
check-prompt-commands: ## Every command the devtools prompt teaches must exist in the binary
	@go build -tags ailang_lang -o bin/ailang ./cmd/ailang
	@/bin/bash tools/check_prompt_commands.sh bin/ailang

# The CLI reference page is rendered from the dispatch table in
# cmd/ailang/commands.go — the only place a command name is written down.
# The renderer and the gate both live in cmd/ailang because the table is
# `package main` and no other package can read it; `-update-cli-reference`
# (not `-update`, which internal/parser/testutil.go already registers on
# flag.CommandLine) turns the gate into the generator.
docs-cli: ## Regenerate docs/docs/reference/cli.md from the CLI dispatch table
	@go test ./cmd/ailang -run TestCLIReferenceMatchesTable -count=1 -update-cli-reference
	@echo "$(GREEN)$(CHECKMARK) docs/docs/reference/cli.md regenerated$(RESET)"

# The gate renders FRESH from the table and compares against the page ON DISK.
# That direction is the point: a gate pointed at the generated artifact measures
# the build, not the intent — which is how this sprint's prompt-truth fix passed
# on a clean checkout and went red after the next build.
#
# There is deliberately NO `git diff --exit-code` arm. It was written and
# removed the same hour: it compares the working tree against the INDEX, so it
# measures "is the tree clean", not "does the page match the table", and it reds
# on the correct workflow — edit a Summary, `make docs-cli`, run the gate before
# committing. In CI the tree is committed, so the on-disk page IS the checked-in
# page and the Go test is the same comparison without the false positive.
#
# TestCLIReferenceCoversEveryRoute is the second arm: the byte-compare alone
# still passes if the renderer drops a whole section, because the page would
# drop it too. That one asserts against the TABLE.
check-cli-docs: ## Every command in the dispatch table appears, correctly, in docs/docs/reference/cli.md
	@go test ./cmd/ailang -run 'TestCLIReference' -count=1
	@echo "$(GREEN)$(CHECKMARK) CLI reference matches the dispatch table$(RESET)"

check-pi-wire-budget: ## Assert the output budget pi ACTUALLY sends (real API call; NOT a CI gate)
	@# Deliberately outside `make ci`: it costs a fraction of a cent, needs
	@# OPENROUTER_API_KEY, and depends on Broadcast ingest. Every config-vs-config
	@# test is blind to this — pi-ai clamps to 32000 downstream of every config file.
	@bash scripts/check_pi_wire_budget.sh $(MODEL)

report-file-sizes: ## Report all files >500 lines
	@echo "$(BOLD)=== File Size Report ===$(RESET)"
	@echo ""
	@FILES=$$(bash scripts/check_file_sizes.sh --print-files); \
	SIZES=$$(printf '%s\n' "$$FILES" | tr '\n' '\0' | xargs -0 wc -l | awk '$$2 != "total" { print $$1, $$2 }' | sort -rn); \
	echo "$(BOLD)CRITICAL (>800 lines):$(RESET)"; \
	printf '%s\n' "$$SIZES" | awk '$$1 > 800 { printf "$(RED)$(WARNING) %s: %d lines$(RESET)\n", $$2, $$1 }'; \
	echo ""; \
	echo "$(BOLD)WARNING (500-800 lines):$(RESET)"; \
	printf '%s\n' "$$SIZES" | awk '$$1 > 500 && $$1 <= 800 { printf "$(YELLOW)$(WARNING) %s: %d lines$(RESET)\n", $$2, $$1 }'; \
	echo ""; \
	CRITICAL=$$(printf '%s\n' "$$SIZES" | awk '$$1 > 800 { count++ } END { print count+0 }'); \
	WARNING=$$(printf '%s\n' "$$SIZES" | awk '$$1 > 500 && $$1 <= 800 { count++ } END { print count+0 }'); \
	echo "Summary: $$CRITICAL files >800 lines, $$WARNING files 500-800 lines"

codebase-health: ## Full codebase health metrics
	@echo "$(BOLD)=== Codebase Health Report ===$(RESET)"
	@echo ""
	@FILES=$$(bash scripts/check_file_sizes.sh --print-files); \
	SIZES=$$(printf '%s\n' "$$FILES" | tr '\n' '\0' | xargs -0 wc -l | awk '$$2 != "total" { print $$1, $$2 }'); \
	TOTAL=$$(printf '%s\n' "$$SIZES" | wc -l | tr -d ' '); \
	SUM=$$(printf '%s\n' "$$SIZES" | awk '{ sum += $$1 } END { print sum+0 }'); \
	AVG=$$(echo "$$SUM / $$TOTAL" | bc); \
	echo "$(BOLD)File Size Metrics:$(RESET)"; \
	echo "  Total files: $$TOTAL"; \
	echo "  Total lines: $$SUM"; \
	echo "  Average size: $$AVG lines/file"; \
	echo ""; \
	echo "$(BOLD)Distribution:$(RESET)"; \
	SMALL=$$(printf '%s\n' "$$SIZES" | awk '$$1 <= 500 { count++ } END { print count+0 }'); \
	MEDIUM=$$(printf '%s\n' "$$SIZES" | awk '$$1 > 500 && $$1 <= 800 { count++ } END { print count+0 }'); \
	LARGE=$$(printf '%s\n' "$$SIZES" | awk '$$1 > 800 { count++ } END { print count+0 }'); \
	echo "  $(GREEN)<=500 lines (good):$(RESET) $$SMALL files"; \
	echo "  $(YELLOW)500-800 lines:$(RESET) $$MEDIUM files"; \
	echo "  $(RED)>800 lines (split):$(RESET) $$LARGE files"; \
	echo ""; \
	if [ $$LARGE -eq 0 ]; then \
		echo "$(GREEN)$(CHECKMARK) Codebase is AI-friendly$(RESET)"; \
	else \
		echo "$(YELLOW)$(WARNING) $$LARGE files need splitting$(RESET)"; \
	fi

largest-files: ## Show 20 largest files
	@echo "$(BOLD)=== 20 Largest Files ===$(RESET)"
	@bash scripts/check_file_sizes.sh --print-files | tr '\n' '\0' | xargs -0 wc -l | \
		awk '$$2 != "total"' | sort -rn | head -20 | \
		awk '{printf "%4d lines: %s\n", $$1, $$2}'

# M-V1-SIMPLIFY-S1: count-and-duplication metrics the 800-line gate cannot see.
simplicity-metrics: ## Bank the v1.0.0 simplicity release-gate table (.ailang/state/simplicity/<date>.json)
	@/bin/bash tools/simplicity_metrics.sh

simplicity-metrics-fast: ## Same, without the timed test-core run
	@/bin/bash tools/simplicity_metrics.sh --no-test

simplicity-audit: ## Weekly: re-measure, diff vs last banked snapshot, exit 2 on regression (simplicity-audit skill)
	@/bin/bash .claude/skills/simplicity-audit/scripts/audit.sh

simplicity-audit-fast: ## Same, without the timed test-core run
	@/bin/bash .claude/skills/simplicity-audit/scripts/audit.sh --fast

verify-gap-map: ## What `ailang verify` proves/skips across the downstream corpora; diff vs last snapshot, exit 2 on regression (AILANG=<bin> CORPORA=a,b ADD=name=dir JOBS= NOBANK=1)
	@go build -o bin/verify-gap-map ./tools/verify-gap-map
	@bin/verify-gap-map --ailang "$(or $(AILANG),ailang)" $(if $(CORPORA),--only "$(CORPORA)") $(if $(ADD),--add "$(ADD)") $(if $(JOBS),--jobs $(JOBS)) $(if $(NOBANK),--no-bank)

check-architecture-closure: ## Check ARCHITECTURE.md's generated language-closure section is current (CI gate)
	@/bin/bash scripts/gen_architecture_closure.sh --check

gen-architecture-closure: ## Regenerate ARCHITECTURE.md's language-closure section from go list -deps
	@/bin/bash scripts/gen_architecture_closure.sh

.PHONY: speed-figures speed-figures-page check-speed-figures
speed-figures: ## After a release, on the Mac Studio: measure the website's speed figures and write them (~2 min)
	@python3 tools/speed_figures.py

speed-figures-page: ## Write the speed page again from the saved figures, without measuring
	@python3 tools/speed_figures.py --page

check-speed-figures: ## The speed page matches its data, and the data does not lag a newer release by over 45 days
	@python3 tools/speed_figures.py --check

perf-sweep: ## Monthly: runtime latency + peak-RSS + alloc/op, diff vs last banked snapshot, exit 2 on regression (perf-sweep skill)
	@/bin/bash .claude/skills/perf-sweep/scripts/sweep.sh

perf-sweep-quick: ## Same, 3 workload runs and count=1 benches (~2 min)
	@/bin/bash .claude/skills/perf-sweep/scripts/sweep.sh --quick

perf-sweep-control: ## Positive control: the sweep must report WORSE and exit 2 on a planted regression
	@/bin/bash .claude/skills/perf-sweep/scripts/sweep.sh --quick --control

# Git hooks versioned in scripts/hooks/. pre-push refuses a push to dev whose std/
# interfaces drift from .stdlib-golden/ (direct pushes bypass PR CI; #1274, #1318).
# Installs into the COMMON git dir, so every worktree of this clone is covered.
# Idempotent; refuses to overwrite a different, unmanaged pre-push hook.
install-hooks: ## Install versioned git hooks (pre-push stdlib freeze gate)
	@bash scripts/hooks/install_hooks.sh

worktree-sweep: ## Dry run: which worktrees/branches have landed and would be removed (see scripts/worktree_sweep.sh)
	@/bin/bash scripts/worktree_sweep.sh

worktree-sweep-apply: ## Remove landed, clean, idle worktrees and landed local branches (logged with SHAs)
	@/bin/bash scripts/worktree_sweep.sh --apply
