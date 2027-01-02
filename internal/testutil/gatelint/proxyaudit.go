package gatelint

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Proxy audit (m-net-effect-proxy-boundary M4, AC-M4.1; upgraded per #612 / D-6).
//
// Loads first-party production packages via `go list -export` + `go/types`
// (type resolution, not token spelling) and detects all five #612 bypass shapes:
//  1. http.Transport composite literals with absent/nil Proxy (aliases & dot imports).
//  2. new(http.Transport) (including aliases) and zero-value var t http.Transport.
//  3. Post-construction client.Transport = <unverified> and tr.Proxy = nil.
//  4. Transport-returning factories returning an unverified transport.
//  5. Custom concrete first-party types implementing net/http.RoundTripper.

// FindingKind identifies which proxy-boundary shape triggered a ProxyFinding.
type FindingKind string

const (
	KindNilProxyLiteral    FindingKind = "nil-proxy-literal"
	KindNewTransport       FindingKind = "new-transport"
	KindZeroTransport      FindingKind = "zero-transport"
	KindPostAssign         FindingKind = "post-assign"
	KindProxyNilAssign     FindingKind = "proxy-nil-assign"
	KindTransportFactory   FindingKind = "transport-factory"
	KindCustomRoundTripper FindingKind = "custom-roundtripper"
)

// ProxyFinding is one production HTTP transport or custom RoundTripper that
// bypasses or requires explicit review of the process egress proxy boundary.
type ProxyFinding struct {
	Path   string      // slash-separated, relative to the scan root
	Line   int         // 1-based source line
	Func   string      // enclosing function or custom RoundTripper type name ("" at package level)
	Kind   FindingKind // finding shape
	Detail string      // human-readable description of the offending construct
}

// Key identifies a finding for the exemption table: "<path>:<func-or-type>".
func (f ProxyFinding) Key() string { return f.Path + ":" + f.Func }

var proxyAuditRoots = []string{"internal", "cmd", "pkg", "serveapi", "runtime", "std", "tests"}

// proxyAuditExemptions are production nil-Proxy transports and custom
// http.RoundTripper implementations verified proxy-safe by construction.
// TestProxyAudit_Repo fails on stale entries so the table cannot rot.
var proxyAuditExemptions = map[string]string{
	"internal/effects/net_proxy.go:directTransport":      "the per-request direct route of netProxyRoundTripper: http.ProxyFromEnvironment already selected NO proxy for this request, and the dialer is pinned to the validated target IP. Giving it a Proxy would re-route a NO_PROXY request and break pinning.",
	"internal/effects/net_proxy.go:netProxyRoundTripper": "the Net/Stream proxy-boundary router itself: calls pol.selectProxy(req) (defaulting to http.ProxyFromEnvironment) on every request and routes through proxyTransport (Proxy: http.ProxyURL) or pinned directTransport.",
	"internal/pkg/authority.go:gatedTransport":           "confinement gate wrapper only: refuses requests under confinement and otherwise delegates unconditionally to g.base.RoundTrip(req) where base is http.DefaultTransport.",
	"pkg/riglease/lease_transport.go:leaseTransport":     "loopback rig-lease header wrapper only: attaches X-Rig-Lease on loopback requests and delegates unconditionally to t.base.RoundTrip (defaulting to http.DefaultTransport).",
	"pkg/ai/ollama/streamstep.go:streamWatchTransport":   "streaming body metrics wrapper only: delegates unconditionally to t.inner.RoundTrip(req) and wraps resp.Body in meteredReader.",
	"pkg/ai/ollama/idlereader.go:idleTimeoutTransport":   "streaming idle-watchdog wrapper only: delegates unconditionally to t.base.RoundTrip(req) (defaulting to streamBaseTransport(), which clones http.DefaultTransport or sets Proxy: http.ProxyFromEnvironment).",
}

type listedPackage struct {
	ImportPath string            `json:"ImportPath"`
	Dir        string            `json:"Dir"`
	GoFiles    []string          `json:"GoFiles"`
	Imports    []string          `json:"Imports"`
	Deps       []string          `json:"Deps"`
	ImportMap  map[string]string `json:"ImportMap"`
	Export     string            `json:"Export"`
	Error      *struct {
		Err string `json:"Err"`
	} `json:"Error"`
}

// ProxyAudit loads and type-checks first-party production Go packages under
// root and returns all proxy-boundary findings in deterministic order.
func ProxyAudit(root string) (findings []ProxyFinding, scanned int, err error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, 0, err
	}
	var patterns []string
	for _, dir := range proxyAuditRoots {
		if info, statErr := os.Stat(filepath.Join(absRoot, dir)); statErr == nil && info.IsDir() {
			patterns = append(patterns, "./"+dir+"/...")
		}
	}
	if len(patterns) == 0 {
		return nil, 0, fmt.Errorf("no scan roots (%s) found under %s", strings.Join(proxyAuditRoots, ", "), absRoot)
	}
	listed, err := goListPackages(absRoot, false, false, patterns)
	if err != nil {
		return nil, 0, err
	}

	firstPartyPkgs := make(map[string]bool, len(listed))
	var targets []listedPackage
	for _, pkg := range listed {
		relDir, relErr := filepath.Rel(absRoot, pkg.Dir)
		if relErr != nil {
			return nil, scanned, relErr
		}
		if skipAuditDir(filepath.ToSlash(relDir)) {
			continue
		}
		if pkg.Error != nil {
			return nil, scanned, fmt.Errorf("load package %s: %s", pkg.ImportPath, pkg.Error.Err)
		}
		firstPartyPkgs[pkg.ImportPath] = true
		scanned += len(pkg.GoFiles)
		if pkg.ImportPath == "net/http" || slices.Contains(pkg.Imports, "net/http") || slices.Contains(pkg.Deps, "net/http") {
			targets = append(targets, pkg)
		}
	}
	if len(targets) == 0 {
		return nil, scanned, nil
	}

	targetPaths := make([]string, len(targets))
	for i, pkg := range targets {
		targetPaths[i] = pkg.ImportPath
	}
	exported, err := goListPackages(absRoot, true, true, targetPaths)
	if err != nil {
		return nil, scanned, err
	}
	exportByPath := make(map[string]string, len(exported))
	for _, pkg := range exported {
		if pkg.Error != nil {
			return nil, scanned, fmt.Errorf("export package %s: %s", pkg.ImportPath, pkg.Error.Err)
		}
		if pkg.Export != "" {
			exportByPath[pkg.ImportPath] = pkg.Export
		}
	}
	if exportByPath["net/http"] == "" {
		return nil, scanned, errors.New("missing net/http export data from go list -export")
	}

	fset := token.NewFileSet()
	imp := newExportImporter(fset, exportByPath)
	httpPkg, err := imp.Import("net/http")
	if err != nil {
		return nil, scanned, fmt.Errorf("import net/http types: %w", err)
	}
	rtObj := httpPkg.Scope().Lookup("RoundTripper")
	if rtObj == nil {
		return nil, scanned, errors.New("net/http.RoundTripper not found in export data")
	}
	rtIface, ok := rtObj.Type().Underlying().(*types.Interface)
	if !ok {
		return nil, scanned, errors.New("net/http.RoundTripper is not an interface")
	}

	for _, pkg := range targets {
		pkgFindings, checkErr := auditListedPackage(absRoot, pkg, fset, imp, rtIface, firstPartyPkgs)
		if checkErr != nil {
			return nil, scanned, checkErr
		}
		findings = append(findings, pkgFindings...)
	}
	slices.SortFunc(findings, func(a, b ProxyFinding) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Func, b.Func))
	})
	return findings, scanned, nil
}

func skipAuditDir(relSlash string) bool {
	if relSlash == "internal/third_party" || strings.HasPrefix(relSlash, "internal/third_party/") {
		return true
	}
	for _, part := range strings.Split(relSlash, "/") {
		if part != "" && part != "." && (strings.HasPrefix(part, ".") || part == "testdata" || part == "vendor" || part == "node_modules") {
			return true
		}
	}
	return false
}

func goListPackages(dir string, export, deps bool, patterns []string) ([]listedPackage, error) {
	args := []string{"list", "-json"}
	if export {
		args = append(args, "-export")
	}
	if deps {
		args = append(args, "-deps")
	}
	args = append(args, patterns...)

	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go %s in %s: %w\n%s", strings.Join(args, " "), dir, err, strings.TrimSpace(stderr.String()))
	}

	var pkgs []listedPackage
	for dec := json.NewDecoder(&stdout); ; {
		var pkg listedPackage
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, fmt.Errorf("decode go list json: %w", err)
		}
		pkgs = append(pkgs, pkg)
	}
}

type exportImporter struct {
	exportByPath map[string]string
	importMap    map[string]string
	cache        map[string]*types.Package
	gc           types.Importer
}

func newExportImporter(fset *token.FileSet, exportByPath map[string]string) *exportImporter {
	ei := &exportImporter{exportByPath: exportByPath, cache: make(map[string]*types.Package)}
	ei.gc = importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		exportFile := ei.exportByPath[path]
		if exportFile == "" {
			return nil, fmt.Errorf("no export data for %q", path)
		}
		return os.Open(exportFile)
	})
	return ei
}

func (e *exportImporter) withImportMap(m map[string]string) *exportImporter {
	return &exportImporter{exportByPath: e.exportByPath, importMap: m, cache: e.cache, gc: e.gc}
}

func (e *exportImporter) Import(path string) (*types.Package, error) {
	resolved := path
	if mapped := e.importMap[path]; mapped != "" {
		resolved = mapped
	}
	if pkg, ok := e.cache[resolved]; ok {
		return pkg, nil
	}
	pkg, err := e.gc.Import(resolved)
	if err != nil {
		return nil, err
	}
	e.cache[resolved] = pkg
	return pkg, nil
}

func auditListedPackage(
	absRoot string, pkg listedPackage, fset *token.FileSet,
	imp *exportImporter, rtIface *types.Interface, firstPartyPkgs map[string]bool,
) ([]ProxyFinding, error) {
	if len(pkg.GoFiles) == 0 {
		return nil, nil
	}
	astFiles := make([]*ast.File, 0, len(pkg.GoFiles))
	fileRel := make(map[*ast.File]string, len(pkg.GoFiles))
	for _, name := range pkg.GoFiles {
		full := filepath.Join(pkg.Dir, name)
		f, err := parser.ParseFile(fset, full, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", full, err)
		}
		rel, err := filepath.Rel(absRoot, full)
		if err != nil {
			return nil, err
		}
		astFiles = append(astFiles, f)
		fileRel[f] = filepath.ToSlash(rel)
	}

	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	tpkg, err := (&types.Config{Importer: imp.withImportMap(pkg.ImportMap)}).Check(pkg.ImportPath, fset, astFiles, info)
	if err != nil {
		return nil, fmt.Errorf("type-check %s: %w", pkg.ImportPath, err)
	}

	return (&packageProxyAnalyzer{
		tpkg: tpkg, fset: fset, files: astFiles, fileRel: fileRel,
		info: info, rtIface: rtIface, firstPartyPkgs: firstPartyPkgs,
		covered: make(map[ast.Node]bool),
	}).run(), nil
}
