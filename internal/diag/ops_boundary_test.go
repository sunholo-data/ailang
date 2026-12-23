package diag_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type goListPkg struct {
	ImportPath   string   `json:"ImportPath"`
	Imports      []string `json:"Imports"`
	TestImports  []string `json:"TestImports"`
	XTestImports []string `json:"XTestImports"`
}

// scanOpsDirectInternalImports decodes `go list -json` output and reports every
// direct import (Imports, TestImports, or XTestImports) of `<mod>/internal/...`
// that is NOT under `<mod>/internal/ops`.
func scanOpsDirectInternalImports(mod string, raw []byte) (pkgCount int, violations []string, err error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	internalPrefix := mod + "/internal/"
	opsPrefix := mod + "/internal/ops"
	for {
		var p goListPkg
		if derr := dec.Decode(&p); derr != nil {
			if derr == io.EOF {
				break
			}
			return pkgCount, nil, derr
		}
		pkgCount++
		check := func(kind string, imps []string) {
			for _, imp := range imps {
				if !strings.HasPrefix(imp, internalPrefix) {
					continue
				}
				if imp == opsPrefix || strings.HasPrefix(imp, opsPrefix+"/") {
					continue
				}
				violations = append(violations, p.ImportPath+" ("+kind+") -> "+imp)
			}
		}
		check("Imports", p.Imports)
		check("TestImports", p.TestImports)
		check("XTestImports", p.XTestImports)
	}
	sort.Strings(violations)
	return pkgCount, violations, nil
}

// TestOpsHasZeroInternalImports is the Stage 3A extraction readiness gate
// (M-PLATFORM-SPLIT-P3A): across linux, darwin, and windows, neither
// cmd/ailang-ops/... nor internal/ops/... may DIRECTLY import any
// github.com/sunholo-data/ailang/internal/... package outside internal/ops/
// (in production code, internal tests, or external tests).
//
// Transitive dependencies through public pkg/* wrappers (e.g., pkg/embed ->
// internal/eval) are legal in Go across separate modules and are intentionally
// NOT flagged — only direct Imports / TestImports / XTestImports are checked.
func TestOpsHasZeroInternalImports(t *testing.T) {
	root := repoRoot(t)
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run("GOOS="+goos, func(t *testing.T) {
			cmd := exec.Command("go", "list", "-json", "./cmd/ailang-ops/...", "./internal/ops/...")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOOS="+goos)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("GOOS=%s go list -json: %v\n%s", goos, err, stderr.String())
			}
			pkgCount, violations, err := scanOpsDirectInternalImports(module, out)
			if err != nil {
				t.Fatalf("decode go list json: %v", err)
			}
			if pkgCount < 20 {
				t.Fatalf("instrument check failed: expected >=20 ops packages, got %d", pkgCount)
			}
			if len(violations) > 0 {
				t.Errorf("GOOS=%s: ops packages directly import %d forbidden internal/* edge(s):\n  %s",
					goos, len(violations), strings.Join(violations, "\n  "))
			}
		})
	}
}

// TestOpsDirectImportScanner_PositiveAndNegativeFixtures proves the scanner is
// neither vacuously passing nor overly broad:
//   - Positive fixture: importing pkg/embed (whose transitive closure reaches
//     internal/eval) passes with 0 violations.
//   - Negative fixture: directly importing internal/eval in Imports,
//     TestImports, or XTestImports is rejected.
func TestOpsDirectImportScanner_PositiveAndNegativeFixtures(t *testing.T) {
	tmp := t.TempDir()
	const testMod = "example.com/fixture"
	files := map[string]string{
		"go.mod":                      "module " + testMod + "\n\ngo 1.24\n",
		"internal/eval/eval.go":       "package eval\nconst Value = 1\n",
		"pkg/embed/embed.go":          "package embed\nimport \"example.com/fixture/internal/eval\"\nvar V = eval.Value\n",
		"internal/ops/good/ok.go":     "package good\nimport _ \"example.com/fixture/pkg/embed\"\n",
		"internal/ops/bad/bad.go":     "package bad\nimport _ \"example.com/fixture/internal/eval\"\n",
		"internal/ops/badt/ok.go":     "package badt\n",
		"internal/ops/badt/b_test.go": "package badt_test\nimport _ \"example.com/fixture/internal/eval\"\n",
	}
	for rel, body := range files {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	runScan := func(pattern string) []string {
		cmd := exec.Command("go", "list", "-json", pattern)
		cmd.Dir = tmp
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list %s: %v\n%s", pattern, err, stderr.String())
		}
		_, v, err := scanOpsDirectInternalImports(testMod, out)
		if err != nil {
			t.Fatalf("scan %s: %v", pattern, err)
		}
		return v
	}

	if v := runScan("./internal/ops/good"); len(v) != 0 {
		t.Fatalf("positive fixture (pkg/embed -> internal/eval) flagged violations: %v", v)
	}
	if v := runScan("./internal/ops/bad"); len(v) != 1 || !strings.Contains(v[0], "(Imports) -> "+testMod+"/internal/eval") {
		t.Fatalf("negative fixture (Imports) got %v, want 1 violation", v)
	}
	if v := runScan("./internal/ops/badt"); len(v) != 1 || !strings.Contains(v[0], "(XTestImports) -> "+testMod+"/internal/eval") {
		t.Fatalf("negative fixture (XTestImports) got %v, want 1 violation", v)
	}
}
