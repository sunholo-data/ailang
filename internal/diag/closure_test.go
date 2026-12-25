package diag_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// M-V1-SIMPLIFICATION-PROGRAM Phase 1.1 (sprint M-V1-SIMPLIFY-S1 M6).
//
// The language core — what `ailang run/check/fmt/prompt/repl` need — must be a
// LEAF of the platform. Today it is not: `effects` reaches `ai`, `secrets`,
// sqlite and websocket; `pipeline` and `repl` reach `telemetry` and through it
// otel + grpc; `prompt` reaches `mcp_client`; `builtins` links the ollama SDK.
// So `ailang fmt` links 112 of 123 internal packages and a 100 MB binary.
// (124 until M-V1-SIMPLIFY-S5 M4 deleted internal/storage/migrate; the live
// numbers are the generated section of ARCHITECTURE.md, not this comment.)
//
// ARCHITECTURE.md draws the boundary but scripts/check_boundaries.sh polices
// it with a grep over direct imports of 13 x 4 packages, so it cannot see any
// of the above (they are transitive, or outside its two lists). This test uses
// the real import graph (`go list -deps`) instead.
//
// It is landed WITH the current leaks listed in closure_expected_violations.txt
// and it fails in BOTH directions:
//   - a violation not in the list  → a new leak; fix it or justify it there
//   - a listed violation no longer present → the list is stale; trim it
//
// so the list can only shrink. When it is empty the boundary is real and the
// gate row "closure_platform_packages = 0 / closure_leak_roots = 0" in
// tools/simplicity_metrics.sh is green by construction.
//
// The three lists (language roots, platform deny-list, third-party leak roots)
// live in tools/simplicity_metrics.sh and are READ from there, so the metric and
// the gate can never disagree about what "the core" is.

const module = "github.com/sunholo-data/ailang"

func repoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// scriptList extracts NAME="a b c" from tools/simplicity_metrics.sh.
func scriptList(t *testing.T, root, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "tools", "simplicity_metrics.sh"))
	if err != nil {
		t.Fatalf("read metrics script: %v", err)
	}
	re := regexp.MustCompile(`(?m)^` + name + `="([^"]+)"`)
	m := re.FindSubmatch(data)
	if m == nil {
		t.Fatalf("tools/simplicity_metrics.sh has no %s=\"...\" line; the metric and this gate share that list", name)
	}
	return strings.Fields(string(m[1]))
}

func expectedViolations(t *testing.T) map[string]bool {
	t.Helper()
	f, err := os.Open("closure_expected_violations.txt")
	if err != nil {
		t.Fatalf("open expected-violations list: %v", err)
	}
	defer f.Close()
	want := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		want[line] = false // false = not yet seen this run
	}
	return want
}

func TestLanguageCoreIsALeaf(t *testing.T) {
	root := repoRoot(t)
	roots := scriptList(t, root, "LANGUAGE_ROOTS")
	platform := scriptList(t, root, "PLATFORM_PKGS")
	leaks := scriptList(t, root, "LEAK_ROOTS")

	args := []string{"list", "-deps"}
	for _, r := range roots {
		args = append(args, "./"+r)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	deps := strings.Split(strings.TrimSpace(string(out)), "\n")

	// Control: prove the graph resolved before trusting any absence. The parser
	// is a genuine dependency of every language root; if it is missing, the
	// build did not resolve and every "not present" below would pass vacuously.
	sawControl := false
	for _, d := range deps {
		if d == module+"/internal/parser" {
			sawControl = true
			break
		}
	}
	if !sawControl {
		t.Fatalf("instrument check failed: %d deps returned but %s/internal/parser absent", len(deps), module)
	}

	// Collect actual violations, keyed the way the expected list spells them.
	actual := map[string]bool{}
	for _, d := range deps {
		for _, p := range platform {
			full := module + "/" + p
			if d == full || strings.HasPrefix(d, full+"/") {
				actual[p] = true
			}
		}
		for _, l := range leaks {
			if strings.HasPrefix(d, l) {
				actual[l] = true
			}
		}
	}

	want := expectedViolations(t)
	var newLeaks, stale []string
	for v := range actual {
		if _, ok := want[v]; ok {
			want[v] = true
		} else {
			newLeaks = append(newLeaks, v)
		}
	}
	for v, seen := range want {
		if !seen {
			stale = append(stale, v)
		}
	}
	sort.Strings(newLeaks)
	sort.Strings(stale)

	for _, v := range newLeaks {
		t.Errorf("NEW leak into the language core: %s is now reachable from %v.\n"+
			"The core must be a leaf of the platform. Move the needed symbol DOWN, register it "+
			"from cmd/ailang at init, or — only with a written reason — add it to "+
			"internal/diag/closure_expected_violations.txt.", v, roots)
	}
	for _, v := range stale {
		t.Errorf("closure_expected_violations.txt lists %s but the core no longer reaches it. "+
			"Delete that line — the list may only shrink, and a stale entry would hide the "+
			"leak coming back.", v)
	}
}

// M-PLATFORM-SPLIT M2 + Stage 3A: TestLanguageBinaryIsALeaf verifies that:
//  1. The language-only CLI build (`go list -deps -tags ailang_lang ./cmd/ailang`)
//     reaches ZERO packages in INTERNAL_TIER_PKGS, MESSAGE_PLANE_PKGS, or
//     EVAL_SUITE_PKGS (`pkg/evalsuite`, `pkg/executor` — while `internal/eval`,
//     the language evaluator, remains explicitly permitted).
//  2. Test dependencies of every language-side internal/ package (`go list -test -deps`)
//     reach ZERO packages in INTERNAL_TIER_PKGS, MESSAGE_PLANE_PKGS, or
//     EVAL_SUITE_PKGS.
//  3. Third-party Go module count of the language-only binary stays at or below
//     the measured v1.3.0 baseline (68 modules, 69 with wazero; default binary links 91).
//
// The deny-lists are read from tools/simplicity_metrics.sh so the metric and
// this CI gate can never drift apart.
func TestLanguageBinaryIsALeaf(t *testing.T) {
	root := repoRoot(t)
	internalTier := scriptList(t, root, "INTERNAL_TIER_PKGS")
	messagePlane := scriptList(t, root, "MESSAGE_PLANE_PKGS")
	evalSuite := scriptList(t, root, "EVAL_SUITE_PKGS")
	denied := append(append(append([]string(nil), internalTier...), messagePlane...), evalSuite...)

	matchesDenied := func(pkg string) (string, bool) {
		for _, p := range denied {
			full := module + "/" + p
			if pkg == full || strings.HasPrefix(pkg, full+"/") {
				return p, true
			}
		}
		return "", false
	}

	// 1. Check `-tags ailang_lang ./cmd/ailang` dependency closure.
	cmd := exec.Command("go", "list", "-deps", "-tags", "ailang_lang", "-f", "{{.ImportPath}}\t{{if .Module}}{{.Module.Path}}{{end}}", "./cmd/ailang")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps -tags ailang_lang ./cmd/ailang: %v", err)
	}

	sawControl := false
	thirdPartyMods := map[string]bool{}
	var binaryLeaks []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, "\t", 2)
		ip := parts[0]
		if ip == module+"/internal/parser" {
			sawControl = true
		}
		if len(parts) == 2 && parts[1] != "" && parts[1] != module {
			thirdPartyMods[parts[1]] = true
		}
		if hit, ok := matchesDenied(ip); ok {
			binaryLeaks = append(binaryLeaks, ip+" (matches "+hit+")")
		}
	}
	if !sawControl {
		t.Fatalf("instrument check failed: %s/internal/parser absent from -tags ailang_lang closure", module)
	}
	if len(binaryLeaks) > 0 {
		sort.Strings(binaryLeaks)
		t.Errorf("language-only binary (-tags ailang_lang) reaches %d ops/message-plane package(s):\n  %s",
			len(binaryLeaks), strings.Join(binaryLeaks, "\n  "))
	}

	// Third-party module ratchet: v1.3.0 measured 68 (down from 91 in default build;
	// remaining OTel/gRPC/SQLite/WebSocket modules come from internal/platform/*).
	// 69 since wazero, which runs machine code for internal/kernel (approved 2026-12-25).
	const maxLangOnlyThirdPartyModules = 69
	if len(thirdPartyMods) > maxLangOnlyThirdPartyModules {
		t.Errorf("language-only binary links %d third-party Go modules (ratchet max %d)",
			len(thirdPartyMods), maxLangOnlyThirdPartyModules)
	}

	// 2. Check test-only imports of every language-side internal/ package.
	listAll := exec.Command("go", "list", "-f", "{{.ImportPath}}\t{{join .TestImports \" \"}} {{join .XTestImports \" \"}}", "./internal/...")
	listAll.Dir = root
	allOut, err := listAll.Output()
	if err != nil {
		t.Fatalf("go list ./internal/...: %v", err)
	}
	var testLeaks []string
	for _, line := range strings.Split(strings.TrimSpace(string(allOut)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		src := parts[0]
		if _, isOps := matchesDenied(src); isOps {
			continue
		}
		if len(parts) < 2 {
			continue
		}
		for _, imp := range strings.Fields(parts[1]) {
			if hit, ok := matchesDenied(imp); ok {
				testLeaks = append(testLeaks, src+" (test) -> "+imp+" (matches "+hit+")")
			}
		}
	}
	if len(testLeaks) > 0 {
		sort.Strings(testLeaks)
		t.Errorf("language-side package tests reach %d ops/message-plane package(s):\n  %s",
			len(testLeaks), strings.Join(testLeaks, "\n  "))
	}
}
