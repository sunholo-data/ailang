# =============================================================================
# EXAMPLE VERIFICATION TARGETS
# =============================================================================

.PHONY: verify-examples verify-examples-toplevel verify-examples-all verify-examples-trace verify-cli-examples examples-status
.PHONY: update-readme update-trace-baselines flag-broken freeze-stdlib verify-stdlib verify-stdlib-selftest check-stable-surface test-check-stable-surface freeze-surface
.PHONY: verify-examples-gate-selftest backfill-manifest-modules sync-examples-manifest validate-manifest-selftest

# Example verification (parallel by default, ~8s vs ~3min sequential)
#
# This is a REAL gate: it exits non-zero when any example fails, while STILL
# writing both report artifacts unconditionally (5+ consumers: tools/build-snapshot,
# scripts/update_readme.go, scripts/flag_broken_examples.go, scripts/update_docs_examples.go,
# docusaurus-deploy.yml). The verifier's own exit code (non-zero on failure) is
# captured and re-raised AFTER the status markdown is printed. Also runs the
# manifest statistics/modules/coverage drift-lint (validate_manifest --ci) so a stale/new example
# whose manifest entry is out of date turns the gate red too.
verify-examples: build ## Verify examples in examples/runnable/ (CI gate — fails on any red example)
	@echo "Verifying examples..."
	@go run ./scripts/verify_examples.go --parallel 8 --json > examples_report.json 2>&1; echo $$? > .examples_rc.tmp
	@go run ./scripts/verify_examples.go --parallel 8 --markdown > examples_status.md 2>&1 || true
	@if [ -f examples_status.md ]; then cat examples_status.md; fi
	@echo "Validating manifest (statistics + modules + runnable coverage)..."
	@go run ./scripts/validate_manifest.go --ci; echo $$? > .manifest_rc.tmp
	@rc=$$(cat .examples_rc.tmp); mrc=$$(cat .manifest_rc.tmp); rm -f .examples_rc.tmp .manifest_rc.tmp; \
		if [ "$$rc" != "0" ]; then echo "❌ verify-examples: one or more examples failed (exit $$rc)"; exit $$rc; fi; \
		if [ "$$mrc" != "0" ]; then echo "❌ verify-examples: manifest statistics/modules/coverage validation failed (exit $$mrc)"; exit $$mrc; fi; \
		echo "✅ verify-examples: all examples pass and manifest is in sync"

.PHONY: vm-parity vm-parity-compiled vm-parity-tests vm-parity-update
vm-parity: build ## Both engines agree on output, errors, refusals, budgets, recursion limits and traces, and match tests/vm_corpus/results.json (~40s)
	@go run ./tools/vm-parity --bin bin/ailang

vm-parity-compiled: build ## vm-parity with every function that can be machine code compiled before its first call
	@AILANG_COMPILE=always go run ./tools/vm-parity --bin bin/ailang

vm-parity-tests: build ## `ailang test` reports the same on both engines, for every file with tests (~40s)
	@go run ./tools/vm-parity --bin bin/ailang --tests

vm-parity-update: build ## Rewrite tests/vm_corpus/exceptions.json and results.json after a meant change or a new program (~2min); review the diff
	@go run ./tools/vm-parity --bin bin/ailang --write

# Gate self-test: guard the CALL-SITE, not just the helper (env-forward lesson).
# Drops a deliberately-broken fixture into examples/runnable/, runs the verifier
# the same way the gate does, and asserts (a) non-zero exit AND (b) both report
# artifacts were STILL written. Always removes the fixture, even on failure.
verify-examples-gate-selftest: build ## Prove the verify-examples gate fails (and still writes artifacts) on a broken example
	@echo "Gate self-test: injecting a deliberately-broken example..."
	@fixture=examples/runnable/_gate_selftest_broken.ail; \
	rpt=$$(mktemp); md=$$(mktemp); \
	printf 'module examples/runnable/_gate_selftest_broken\nexport func main() -> int = "not an int"\n' > $$fixture; \
	trap "rm -f $$fixture $$rpt $$md" EXIT; \
	go run ./scripts/verify_examples.go --parallel 8 --json > $$rpt 2>&1; rc=$$?; \
	go run ./scripts/verify_examples.go --parallel 8 --markdown > $$md 2>&1 || true; \
	fail=0; \
	if [ "$$rc" = "0" ]; then echo "❌ SELF-TEST FAIL: verifier exited 0 on a broken example"; fail=1; \
		else echo "✓ verifier exited non-zero ($$rc) on the broken example"; fi; \
	if [ ! -s $$rpt ]; then echo "❌ SELF-TEST FAIL: examples_report.json not written"; fail=1; \
		else echo "✓ examples_report.json written on failure"; fi; \
	if [ ! -s $$md ]; then echo "❌ SELF-TEST FAIL: examples_status.md not written"; fail=1; \
		else echo "✓ examples_status.md written on failure"; fi; \
	if [ "$$fail" != "0" ]; then exit 1; fi; \
	echo "✅ gate self-test passed: broken example -> non-zero exit AND artifacts written"

# Regenerate derived manifest statistics and parser-backed modules. Commit the result.
backfill-manifest-modules: sync-examples-manifest ## Alias for sync-examples-manifest

sync-examples-manifest: ## Sync derived modules and statistics in examples/manifest.json
	@go run ./scripts/backfill_manifest_modules.go

# Isolated positive/negative controls; never rewrites the real manifest.
validate-manifest-selftest: ## Prove statistics, modules and runnable coverage gates
	@python3 scripts/test_manifest_sync.py

# Gate the TOP-LEVEL examples/*.ail directory, which verify-examples (above)
# does NOT cover — it only checks examples/runnable/. That gap let 8 examples
# ship using `++` on strings (list-only since v0.13.0) plus 2 missing imports,
# none caught by CI. Every top-level example must type-check; runnable ones must
# run; AI/network + known-bug examples are skipped WITH a logged reason.
verify-examples-toplevel: build ## Gate top-level examples/*.ail (type-check all + run runnable)
	@./tools/verify_examples.sh

verify-examples-all: build ## Verify ALL examples with threshold gate (60%)
	@echo "Verifying all examples with threshold gate..."
	@go run ./scripts/verify_examples.go --all --parallel 8 --threshold 60

verify-examples-trace: build ## Verify examples with trace capture + determinism replay
	@echo "Verifying examples with trace determinism..."
	@go run ./scripts/verify_examples.go --trace

update-trace-baselines: build ## Regenerate trace baselines for all passing examples
	@echo "Updating trace baselines..."
	@go run ./scripts/verify_examples.go --trace --update-baselines

verify-cli-examples: ## Verify CLI examples from documentation
	@echo "Verifying CLI examples..."
	@./tools/verify_cli_examples.sh

examples-status: build ## Quick one-line example status
	@go run ./scripts/verify_examples.go --all 2>&1 | grep "Examples:"

# README & documentation updates
update-readme: build ## Update README with example status
	@echo "Verifying examples..."
	@go run ./scripts/verify_examples.go --json > examples_report.json 2>&1 || true
	@go run ./scripts/verify_examples.go --markdown > examples_status.md 2>&1 || true
	@if [ -f examples_report.json ]; then go run ./scripts/update_readme.go; fi
	@if [ -f examples_report.json ]; then go run ./scripts/update_docs_examples.go; fi

flag-broken: verify-examples ## Add warning headers to broken examples
	@echo "Flagging broken examples..."
	@go run ./scripts/flag_broken_examples.go

# Standard library interface management
freeze-stdlib: ## Freeze std/ library interfaces (create golden checksums)
	@echo "Freezing std/ library interfaces..."
	@tools/freeze-stdlib.sh

verify-stdlib: build ## Verify std/ library interface stability
	@echo "Verifying std/ library interfaces..."
	@tools/verify-stdlib.sh

# The 1.x Stable promise for std/ (m-v1-release-gates §4): compares the working-tree
# goldens with the goldens at the last final tag. Removing, re-typing, changing the
# effects of, or lowering the tier of a Stable export fails unless
# stability/overrides.yaml accepts it. verify-stdlib proves goldens == code. The gate is
# an AILANG program (tools/stable_surface/): rules.ail decides, main.ail reads git and
# files. It runs on the binary just built and may run only git's four read-only commands.
# It also compares the CLI commands, hosted MCP tools and error codes (§4.7):
# surfaces.ail decides those from .surface-golden/*.json, which freeze-surface writes.
STABLE_SURFACE_ARGS ?=
check-stable-surface: build ## Fail on a breaking change to the Stable surface (stdlib, CLI, MCP tools, error codes) since the last final release (CI gate)
	@$(BUILD_DIR)/$(BINARY) run --caps IO,FS,Process,Env \
		--process-allowlist git:describe,git:rev-parse,git:ls-tree,git:show \
		--entry main tools/stable_surface/main.ail $(STABLE_SURFACE_ARGS)

test-check-stable-surface: build ## The stable-surface gate's own controls (each rule has a case that must go red)
	@$(BUILD_DIR)/$(BINARY) test tools/stable_surface/rules.ail tools/stable_surface/rules_test.ail
	@$(BUILD_DIR)/$(BINARY) test tools/stable_surface/surfaces_test.ail

# Rewrite .surface-golden/{cli,mcp,error_codes}.json from the code. Each is kept fresh
# by a go test (the same tests without the flag fail when a file is stale), so commit
# the result; check-stable-surface then says whether the change breaks a Stable item.
freeze-surface: ## Regenerate the CLI, MCP and error-code surface snapshots (.surface-golden/)
	@go test ./cmd/ailang/ -run '^TestCLISurfaceGolden$$' -count=1 -update-surface-golden
	@go test ./internal/apiserver/ -run '^TestMCPSurfaceGolden$$' -count=1 -update-surface-golden
	@go test ./tools/gen-error-codes/ -run '^TestErrorCodeSurfaceGolden$$' -count=1 -update-surface-golden

# Prove the freeze gate actually FAILS on an interface change. Between 2026-05-22
# (v0.0.12) and 2026-08-13 this gate was dead — wrong stdlib path, `ailang iface`
# rejecting every std/ file, and `set -e` + `2>/dev/null` killing it with no
# message — and nothing noticed, because "make verify-stdlib exits non-zero" and
# "the gate is broken" look identical from outside. A green gate is not evidence;
# a gate that goes red on a real change is.
verify-stdlib-selftest: build ## Prove the stdlib freeze gate fails on a real interface change
	@echo "Gate self-test: adding a temporary export to std/option..."
	@SELFTEST_BK=$$(mktemp "$${TMPDIR:-/tmp}/ailang-selftest-option.XXXXXX") || exit 1; \
	SELFTEST_OUT=$$(mktemp "$${TMPDIR:-/tmp}/ailang-selftest-out.XXXXXX") || { rm -f "$$SELFTEST_BK"; exit 1; }; \
	cp std/option.ail "$$SELFTEST_BK"; \
	trap 'cp "$$SELFTEST_BK" std/option.ail; rm -f "$$SELFTEST_BK" "$$SELFTEST_OUT"' EXIT; \
	printf '\n-- temporary export injected by verify-stdlib-selftest\nexport pure func selftestCanary(x: int) -> int = x\n' >> std/option.ail; \
	if tools/verify-stdlib.sh >"$$SELFTEST_OUT" 2>&1; then \
		echo "❌ SELF-TEST FAIL: gate exited 0 despite a new export in std/option"; \
		rm -f "$$SELFTEST_OUT"; exit 1; \
	else \
		echo "✓ gate exited non-zero on the injected export"; \
	fi; \
	if grep -q "option: interface changed" "$$SELFTEST_OUT"; then \
		echo "✓ gate named the changed module (std/option)"; \
	else \
		echo "❌ SELF-TEST FAIL: gate failed but never named std/option"; \
		cat "$$SELFTEST_OUT"; rm -f "$$SELFTEST_OUT"; exit 1; \
	fi; \
	if grep -q "selftestCanary" "$$SELFTEST_OUT"; then \
		echo "✓ gate showed the actual diff (the new symbol appears)"; \
	else \
		echo "❌ SELF-TEST FAIL: no diff shown — operators cannot see WHAT changed"; \
		cat "$$SELFTEST_OUT"; rm -f "$$SELFTEST_OUT"; exit 1; \
	fi; \
	rm -f "$$SELFTEST_OUT"; \
	echo "✅ stdlib gate self-test passed: interface change -> non-zero + named module + diff"
	@echo "Gate self-test (missing-golden arm): removing option's golden..."
	@( GOLDEN_BK=$$(mktemp "$${TMPDIR:-/tmp}/ailang-selftest-golden.XXXXXX") || exit 1; \
	ARM_OUT=$$(mktemp "$${TMPDIR:-/tmp}/ailang-selftest-arm-out.XXXXXX") || { rm -f "$$GOLDEN_BK"; exit 1; }; \
	cp .stdlib-golden/option.sha256 "$$GOLDEN_BK" || { rm -f "$$GOLDEN_BK" "$$ARM_OUT"; exit 1; }; \
	trap 'cp "$$GOLDEN_BK" .stdlib-golden/option.sha256; rm -f "$$GOLDEN_BK" "$$ARM_OUT"' EXIT; \
	rm -f .stdlib-golden/option.sha256; \
	if tools/verify-stdlib.sh >"$$ARM_OUT" 2>&1; then \
		echo "❌ SELF-TEST FAIL: gate exited 0 with option's golden missing"; exit 1; \
	fi; \
	grep -q "option: no golden file" "$$ARM_OUT" || { \
		echo "❌ SELF-TEST FAIL: gate failed but never reported option as UNCOVERED"; \
		cat "$$ARM_OUT"; exit 1; }; \
	echo "✓ missing golden -> non-zero + module reported UNCOVERED" )
	@echo "Gate self-test (alias-integrity arm): the historical name must reach the live gate..."
	@$(MAKE) -pn 2>/dev/null | grep -qE '^test-stdlib-freeze:[[:space:]]*verify-stdlib[[:space:]]*$$' || { \
		echo "❌ SELF-TEST FAIL: test-stdlib-freeze no longer delegates to verify-stdlib"; exit 1; }
	@$(MAKE) -n test-stdlib-freeze 2>&1 | grep -q 'tools/verify-stdlib.sh' || { \
		echo "❌ SELF-TEST FAIL: test-stdlib-freeze does not reach tools/verify-stdlib.sh"; exit 1; }
	@echo "✓ alias intact: test-stdlib-freeze -> verify-stdlib -> tools/verify-stdlib.sh"
