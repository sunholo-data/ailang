package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pkg"
	"github.com/sunholo-data/ailang/internal/testutil"
)

// M-PKG-PARALLEL-AGENTS C7: `ailang pkg docs <vendor/name>/<module>`.

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func manifestTOML(name, version, module string, deps map[string]string, effects string) string {
	var b strings.Builder
	b.WriteString("[package]\nname = \"" + name + "\"\nversion = \"" + version + "\"\nedition = \"1\"\n")
	b.WriteString("[exports]\nmodules = [\"" + module + "\"]\n")
	if len(deps) > 0 {
		b.WriteString("[dependencies]\n")
		for n, p := range deps {
			b.WriteString("\"" + n + "\" = {path = \"" + p + "\"}\n")
		}
	}
	b.WriteString("[effects]\nmax = [" + effects + "]\n")
	return b.String()
}

func lockPackage(t *testing.T, dir string) {
	t.Helper()
	m, err := pkg.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := pkg.ResolveDependenciesFrom(m, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := pkg.NewLockFile(pkg.LockedFromResolved(resolved), "test").Save(dir); err != nil {
		t.Fatal(err)
	}
}

const shapesV1 = `module c7/dep/shapes

export type Shape = Circle(int) | Sq(int)

export pure func area(s: Shape) -> int
  requires { true }
  ensures { result >= 0 }
{ match s { Circle(r) => r * r * 3, Sq(x) => x * x } }

export func testArea() -> bool = area(Sq(2)) == 4
`

// shapesV2 is what a NEWER cached release looks like: a different signature.
const shapesV2 = `module c7/dep/shapes

export type Shape = Circle(int) | Sq(int)

export pure func area(s: Shape, scale: int) -> int = scale
`

func docsOutput(t *testing.T, cwd, arg string, signatures bool) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	err := runPkgModuleDocs(&buf, cwd, arg, signatures)
	return buf.String(), err
}

// TestPkgDocsModuleFromLock covers TST-PKGPAR-29 and -31: inside a dependent
// the page describes the LOCKED dependency, even when the cache holds a newer
// release with a different signature.
func TestPkgDocsModuleFromLock(t *testing.T) {
	home := t.TempDir()
	testutil.SetHomeDir(t, home)
	writeFiles(t, filepath.Join(home, ".ailang", "cache", "registry", "c7", "dep", "0.2.0"), map[string]string{
		"ailang.toml": manifestTOML("c7/dep", "0.2.0", "c7/dep/shapes", nil, ""),
		"shapes.ail":  shapesV2,
	})

	ws := t.TempDir()
	dep, app := filepath.Join(ws, "dep"), filepath.Join(ws, "app")
	writeFiles(t, dep, map[string]string{
		"ailang.toml": manifestTOML("c7/dep", "0.1.0", "c7/dep/shapes", nil, ""),
		"shapes.ail":  shapesV1,
	})
	writeFiles(t, app, map[string]string{
		"ailang.toml": manifestTOML("c7/app", "0.1.0", "c7/app/main", map[string]string{"c7/dep": "../dep"}, ""),
		"main.ail":    "module c7/app/main\nimport pkg/c7/dep/shapes (Sq, area)\nexport pure func main() -> int = area(Sq(3))\n",
	})
	lockPackage(t, app)
	before, _ := os.ReadDir(app)

	out, err := docsOutput(t, app, "c7/dep/shapes", false)
	if err != nil {
		t.Fatalf("pkg docs: %v\n%s", err, out)
	}
	for _, want := range []string{
		"# pkg/c7/dep/shapes\n",
		"c7/dep@0.1.0, from ailang.lock\n",
		"import pkg/c7/dep/shapes (Shape, Circle, Sq, area)\n",
		"type Shape = Circle(int) | Sq(int)",
		"area : (Shape)->int\n",
		"ensures (result >= 0)",
		"## Test helpers",
		"testArea : (())->bool",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("page lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "scale") || strings.Contains(out, "0.2.0") {
		t.Errorf("page shows the newer cached release, not the locked one:\n%s", out)
	}
	if api := out[:strings.Index(out, "## Test helpers")]; strings.Contains(api, "testArea") {
		t.Errorf("test helper listed as API:\n%s", out)
	}

	// Both front doors render the same bytes.
	twin, err := docsOutput(t, app, "pkg/c7/dep/shapes", false)
	if err != nil || twin != out {
		t.Errorf("`docs pkg/...` differs from `pkg docs ...` (err %v):\n%s\nvs\n%s", err, twin, out)
	}

	sigs, err := docsOutput(t, app, "c7/dep", true)
	if err != nil {
		t.Fatalf("--signatures: %v\n%s", err, sigs)
	}
	if !strings.Contains(sigs, "module pkg/c7/dep/shapes\n") || !strings.Contains(sigs, "area : (Shape)->int  -- requires true; ensures (result >= 0)") {
		t.Errorf("--signatures output:\n%s", sigs)
	}

	// Reading docs writes nothing into the caller's package: other agents in a
	// shared checkout hash these files.
	after, _ := os.ReadDir(app)
	if len(after) != len(before) {
		t.Errorf("pkg docs changed the caller's directory: %d entries before, %d after", len(before), len(after))
	}
}

// TestPkgDocsModuleTransitiveFromLock: a dependency module that imports another
// package and has effects the caller's ceiling does not allow. A real build
// compiles it under its own package identity; the docs must too (built from the
// dependency's directory it cannot resolve its import, and built as the caller's
// module it trips the caller's ceiling).
func TestPkgDocsModuleTransitiveFromLock(t *testing.T) {
	testutil.SetHomeDir(t, t.TempDir())
	ws := t.TempDir()
	writeFiles(t, filepath.Join(ws, "base"), map[string]string{
		"ailang.toml": manifestTOML("c7/base", "0.1.0", "c7/base/util", nil, ""),
		"util.ail":    "module c7/base/util\nexport pure func twice(x: int) -> int = x * 2\n",
	})
	writeFiles(t, filepath.Join(ws, "mid"), map[string]string{
		"ailang.toml": manifestTOML("c7/mid", "0.1.0", "c7/mid/report", map[string]string{"c7/base": "../base"}, `"IO"`),
		"report.ail":  "module c7/mid/report\nimport std/io (println)\nimport pkg/c7/base/util (twice)\nexport func report(x: int) -> () ! {IO} = println(show(twice(x)))\n",
	})
	app := filepath.Join(ws, "app")
	writeFiles(t, app, map[string]string{
		"ailang.toml": manifestTOML("c7/app", "0.1.0", "c7/app/main", map[string]string{"c7/mid": "../mid"}, ""),
		"main.ail":    "module c7/app/main\nexport pure func main() -> int = 1\n",
	})
	// mid has NO lock of its own, like every published package (the publish
	// stage strips it); only the caller's flat lock knows c7/base.
	lockPackage(t, app)

	out, err := docsOutput(t, app, "c7/mid/report", false)
	if err != nil {
		t.Fatalf("pkg docs of a module with a transitive import: %v\n%s", err, out)
	}
	if !strings.Contains(out, "report : (int)->()!{IO}") {
		t.Errorf("page:\n%s", out)
	}
}

// TestPkgDocsModuleFromCache covers TST-PKGPAR-30: outside a package the
// highest SEMVER cached version is read (0.10.0 sorts before 0.9.0 by name), the
// header says it is not the lock, @version pins, an unknown module names the
// exports.
func TestPkgDocsModuleFromCache(t *testing.T) {
	home := t.TempDir()
	testutil.SetHomeDir(t, home)
	for v, sig := range map[string]string{"0.9.0": "(x: int) -> int = x", "0.10.0": "(x: int, y: int) -> int = x + y"} {
		writeFiles(t, filepath.Join(home, ".ailang", "cache", "registry", "c7", "lib", v), map[string]string{
			"ailang.toml": manifestTOML("c7/lib", v, "c7/lib/calc", nil, ""),
			"calc.ail":    "module c7/lib/calc\nexport pure func add" + sig + "\n",
		})
	}
	outside := t.TempDir()

	out, err := docsOutput(t, outside, "c7/lib/calc", false)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "c7/lib@0.10.0, from the registry cache, not your lock") || !strings.Contains(out, "add : (int,int)->int") {
		t.Errorf("want 0.10.0 from the cache:\n%s", out)
	}

	pinned, err := docsOutput(t, outside, "c7/lib@0.9.0/calc", false)
	if err != nil || !strings.Contains(pinned, "c7/lib@0.9.0,") || !strings.Contains(pinned, "add : (int)->int") {
		t.Errorf("@0.9.0 not honoured (err %v):\n%s", err, pinned)
	}

	_, err = docsOutput(t, outside, "c7/lib/nope", false)
	if err == nil || !strings.Contains(err.Error(), "c7/lib/calc") {
		t.Errorf("unknown module must name the exports, got %v", err)
	}
}

func TestParsePkgModuleTarget(t *testing.T) {
	for in, want := range map[string]pkgModuleTarget{
		"sunholo/x/services/a":     {Pkg: "sunholo/x", Module: "services/a"},
		"pkg/sunholo/x/services/a": {Pkg: "sunholo/x", Module: "services/a"},
		"sunholo/x@1.2.3/a":        {Pkg: "sunholo/x", Version: "1.2.3", Module: "a"},
		"sunholo/x":                {Pkg: "sunholo/x"},
	} {
		got, err := parsePkgModuleTarget(in)
		if err != nil || got != want {
			t.Errorf("%q: got %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"sunholo", "sunholo/x@/a", "/x/a"} {
		if _, err := parsePkgModuleTarget(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestIsTestHelperName(t *testing.T) {
	for name, want := range map[string]bool{"testArea": true, "test_area": true, "testing": false, "test": false, "tester": false, "attest": false} {
		if got := isTestHelperName(name); got != want {
			t.Errorf("%q: got %v want %v", name, got, want)
		}
	}
}
