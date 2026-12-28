package pkg

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/stdlibhistory"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/std"
)

// DevStdlibOverlayEnv opts in to allowing unreleased stdlib symbols that exist
// in the installed binary's embedded std/ but are not yet recorded in the
// historical tagged release ledger (e.g. developing against HEAD before the
// next release tag regenerates stdlib-history.json). Unset by default so
// tagged releases and the registry validator keep strict PUB027 enforcement.
const DevStdlibOverlayEnv = config.EnvDevStdlib

// DevStdlibOverlayEnabled reports whether AILANG_DEV_STDLIB=1 is set.
func DevStdlibOverlayEnabled() bool {
	return config.DevStdlib()
}

var (
	embeddedStdlibOnce    sync.Once
	embeddedStdlibExports map[string]bool
)

func loadEmbeddedStdlibExports() map[string]bool {
	embeddedStdlibOnce.Do(func() {
		exports := make(map[string]bool)
		_ = fs.WalkDir(std.FS, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ail") {
				return nil
			}
			data, rerr := fs.ReadFile(std.FS, path)
			if rerr != nil {
				return nil
			}
			mod, scanned := stdlibhistory.ScanSource(data)
			if mod == "" {
				return nil
			}
			for _, exp := range scanned {
				exports[mod+"."+exp.Name] = true
			}
			return nil
		})
		embeddedStdlibExports = exports
	})
	return embeddedStdlibExports
}

// IsInEmbeddedStdlib reports whether (module, name) is exported by the current
// binary's embedded std/*.ail files.
func IsInEmbeddedStdlib(module, name string) bool {
	return loadEmbeddedStdlibExports()[module+"."+name]
}

// FilterDevStdlibViolations splits violations into those that remain strict
// floor failures and unreleased-symbol violations that exist in the installed
// binary's embedded std/. Symbols present in embedded std/ are classified as
// overlay entries when they are either missing from the tagged ledger
// (ViolationUnknownSymbol) or recorded under the ledger's current unreleased
// head version (ViolationBeforeFloor with Introduced == GeneratedFrom()).
// Older before-floor violations, removed symbols, and genuine typos remain in
// remaining.
func FilterDevStdlibViolations(violations []stdlibhistory.Violation) (remaining, overlay []stdlibhistory.Violation) {
	currentGen := stdlibhistory.Default().GeneratedFrom()
	for _, v := range violations {
		if IsInEmbeddedStdlib(v.Module, v.Name) {
			if v.Kind == stdlibhistory.ViolationUnknownSymbol ||
				(v.Kind == stdlibhistory.ViolationBeforeFloor && currentGen != "" && v.Introduced == currentGen) {
				overlay = append(overlay, v)
				continue
			}
		}
		remaining = append(remaining, v)
	}
	return remaining, overlay
}

// AuditStdlibFloor scans every .ail source file under pkgDir and checks all
// referenced stdlib symbols against the declared [package] ailang floor using
// the embedded stdlib release ledger (M-PKG-VERSION-FLOOR-CONTRACT, #2685).
//
// Empty, "dev", and "unknown" floors return no violations (matching
// SatisfiesAILANGVersion). Built-in structural type constructors owned by a
// stdlib module (such as `import std/map (Map)` and `import std/array (Array)`)
// are accepted cleanly. When AILANG_DEV_STDLIB=1 is set, symbols missing from
// the tagged release ledger that DO exist in the installed binary's embedded
// std/ are allowed cleanly; stale floors, removed symbols, and unknown typos
// remain violations.
func AuditStdlibFloor(pkgDir, floor string) ([]stdlibhistory.Violation, error) {
	if strings.TrimSpace(floor) == "" {
		return nil, nil
	}
	files, err := discoverStdlibAuditFiles(pkgDir)
	if err != nil {
		return nil, err
	}
	return AuditStdlibFloorFiles(pkgDir, floor, files)
}

// AuditStdlibFloorFiles checks the given .ail source files against floor.
// File paths in returned violations are normalized relative to pkgDir when
// possible.
func AuditStdlibFloorFiles(pkgDir, floor string, files []string) ([]stdlibhistory.Violation, error) {
	if strings.TrimSpace(floor) == "" {
		return nil, nil
	}
	var refs []stdlibhistory.ImportRef
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		shown := f
		if pkgDir != "" {
			if rel, relErr := filepath.Rel(pkgDir, f); relErr == nil && !strings.HasPrefix(rel, "..") {
				shown = filepath.ToSlash(rel)
			}
		}
		for _, ref := range CollectStdlibImportsFromSource(shown, data) {
			if types.IsStructuralTypeOf(ref.Name, ref.Module) {
				continue
			}
			refs = append(refs, ref)
		}
	}
	viols, err := stdlibhistory.Check(floor, refs)
	if err != nil {
		return nil, err
	}
	if DevStdlibOverlayEnabled() {
		viols, _ = FilterDevStdlibViolations(viols)
	}
	return viols, nil
}

// discoverStdlibAuditFiles walks pkgDir for .ail files, skipping hidden
// directories, vendor/node_modules, and leftover named-test body debris.
func discoverStdlibAuditFiles(pkgDir string) ([]string, error) {
	var files []string
	err := filepath.Walk(pkgDir, SkipVanished(pkgDir, func(path string, fi os.FileInfo, werr error) error {
		if werr != nil {
			return werr
		}
		if fi.IsDir() {
			name := fi.Name()
			if path != pkgDir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(fi.Name(), ".ail") || IsNamedTestBodyFile(fi.Name()) {
			return nil
		}
		files = append(files, path)
		return nil
	}))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// CollectStdlibImportsFromSource parses a single AILANG source file and
// returns every stdlib symbol referenced via selective imports (`import std/x
// (a, b as c)`) or module-alias member access (`import std/x as X` + `X.a`).
//
// Completeness note (M-PKG-VERSION-FLOOR-CONTRACT V10): whole-module stdlib
// imports (`import std/list`) are unsupported in AILANG (IMP012), so selective
// imports and module-alias member accesses exhaust every legal stdlib
// reference form. If AILANG ever adds another stdlib import form, extend this
// walker and its completeness test in stdlibfloor_test.go.
func CollectStdlibImportsFromSource(filename string, src []byte) []stdlibhistory.ImportRef {
	l := lexer.New(string(src), filename)
	p := parser.New(l)
	file := p.ParseFile()
	if file == nil {
		return nil
	}

	type dedupKey struct {
		mod  string
		name string
	}
	seen := map[dedupKey]int{} // earliest 1-based line
	record := func(mod, name string, line int) {
		if mod == "" || name == "" {
			return
		}
		k := dedupKey{mod: mod, name: name}
		if prev, ok := seen[k]; !ok || (line > 0 && (prev == 0 || line < prev)) {
			seen[k] = line
		}
	}

	aliases := map[string]string{} // local alias -> std/<mod>
	for _, imp := range file.Imports {
		if imp == nil || imp.IsPackage || imp.IsRelative {
			continue
		}
		if !strings.HasPrefix(imp.Path, "std/") {
			continue
		}
		for i, sym := range imp.Symbols {
			line := imp.Pos.Line
			if i < len(imp.SymbolPos) && imp.SymbolPos[i].Line > 0 {
				line = imp.SymbolPos[i].Line
			}
			record(imp.Path, sym, line)
		}
		if imp.ModuleAlias != "" {
			aliases[imp.ModuleAlias] = imp.Path
		}
	}

	if len(aliases) > 0 {
		w := &stdlibAliasWalker{aliases: aliases, record: record}
		w.walkFile(file)
	}

	out := make([]stdlibhistory.ImportRef, 0, len(seen))
	for k, line := range seen {
		out = append(out, stdlibhistory.ImportRef{
			Module: k.mod,
			Name:   k.name,
			File:   filename,
			Line:   line,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// stdlibAliasWalker traverses an AST to resolve `<Alias>.<Field>` member
// accesses against module-alias stdlib imports, respecting local shadowing
// (function parameters, lambdas, let/letrec, block lets, match patterns,
// forall binders). Adapted from internal/pipeline/warn_deprecated_ast.go and
// extended to visit function bodies and contracts as well as test/property
// blocks.
type stdlibAliasWalker struct {
	aliases map[string]string
	record  func(mod, name string, line int)
}

func (w *stdlibAliasWalker) walkFile(f *ast.File) {
	for _, fd := range f.Funcs {
		if fd == nil {
			continue
		}
		w.walkFuncDecl(fd)
	}
	for _, st := range f.Statements {
		switch n := st.(type) {
		case nil:
			continue
		case *ast.FuncDecl:
			// Already walked via f.Funcs.
		case *ast.TypeDecl:
			// Type declarations hold no expressions.
		case *ast.TestDecl:
			w.walk(&ast.Block{Exprs: n.Body}, nil)
		case *ast.PropertyDecl:
			w.walkProperty(n.Property, nil)
		default:
			if expr, ok := st.(ast.Expr); ok {
				w.walk(expr, nil)
			} else {
				w.walkFields(reflect.ValueOf(st), nil)
			}
		}
	}
}

func (w *stdlibAliasWalker) walkFuncDecl(fd *ast.FuncDecl) {
	fnScope := withBoundNames(nil, astParamNames(fd.Params)...)
	if fd.Body != nil {
		w.walk(fd.Body, fnScope)
	}
	for _, p := range fd.Properties {
		w.walkProperty(p, fnScope)
	}
	for _, tc := range fd.Tests {
		if tc == nil {
			continue
		}
		for _, in := range tc.Inputs {
			w.walk(in, nil)
		}
		w.walk(tc.Expected, nil)
	}
}

func (w *stdlibAliasWalker) walkProperty(p *ast.Property, outer map[string]bool) {
	if p == nil {
		return
	}
	var names []string
	for _, b := range p.Binders {
		if b != nil {
			names = append(names, b.Name)
		}
	}
	w.walk(p.Expr, withBoundNames(outer, names...))
}

func (w *stdlibAliasWalker) walk(n interface{}, scope map[string]bool) {
	switch x := n.(type) {
	case nil:
		return
	case *ast.RecordAccess:
		if x == nil {
			return
		}
		if id, ok := x.Record.(*ast.Identifier); ok && id != nil && !scope[id.Name] {
			if mod, isAlias := w.aliases[id.Name]; isAlias {
				w.record(mod, x.Field, x.Pos.Line)
				return
			}
		}
		w.walk(x.Record, scope)
	case *ast.Lambda:
		if x != nil {
			w.walk(x.Body, withBoundNames(scope, astParamNames(x.Params)...))
		}
	case *ast.FuncLit:
		if x != nil {
			w.walk(x.Body, withBoundNames(scope, astParamNames(x.Params)...))
		}
	case *ast.Let:
		if x != nil {
			w.walk(x.Value, scope)
			w.walk(x.Body, withBoundNames(scope, x.Name))
		}
	case *ast.LetPattern:
		if x != nil {
			w.walk(x.Value, scope)
			w.walk(x.Body, withBoundNames(scope, astPatternVars(x.Pattern)...))
		}
	case *ast.LetRec:
		if x != nil {
			inner := withBoundNames(scope, x.Name)
			w.walk(x.Value, inner)
			w.walk(x.Body, inner)
		}
	case *ast.Block:
		if x == nil {
			return
		}
		s := scope
		for _, e := range x.Exprs {
			w.walk(e, s)
			switch b := e.(type) {
			case *ast.Let:
				if b != nil && b.Body == nil {
					s = withBoundNames(s, b.Name)
				}
			case *ast.LetPattern:
				if b != nil && b.Body == nil {
					s = withBoundNames(s, astPatternVars(b.Pattern)...)
				}
			case *ast.LetRec:
				if b != nil && b.Body == nil {
					s = withBoundNames(s, b.Name)
				}
			}
		}
	case *ast.Match:
		if x == nil {
			return
		}
		w.walk(x.Expr, scope)
		for _, c := range x.Cases {
			if c == nil {
				continue
			}
			inner := withBoundNames(scope, astPatternVars(c.Pattern)...)
			w.walk(c.Guard, inner)
			w.walk(c.Body, inner)
		}
	case *ast.ForallExpr:
		if x != nil {
			w.walk(x.Lo, scope)
			w.walk(x.Hi, scope)
			w.walk(x.Body, withBoundNames(scope, x.Var))
		}
	default:
		w.walkFields(reflect.ValueOf(n), scope)
	}
}

var (
	astPosType  = reflect.TypeOf(ast.Pos{})
	astSpanType = reflect.TypeOf(ast.Span{})
	astExprType = reflect.TypeOf((*ast.Expr)(nil)).Elem()
	astTypeType = reflect.TypeOf((*ast.Type)(nil)).Elem()
)

func (w *stdlibAliasWalker) walkFields(v reflect.Value, scope map[string]bool) {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return
		}
		if v.Type().Implements(astTypeType) && !v.Elem().Type().Implements(astExprType) {
			return
		}
		w.walk(v.Elem().Interface(), scope)
	case reflect.Ptr:
		if v.IsNil() {
			return
		}
		if v.Type().Implements(astExprType) {
			w.walkStruct(v.Elem(), scope)
			return
		}
		if v.Type().Implements(astTypeType) {
			return
		}
		w.walkFields(v.Elem(), scope)
	case reflect.Struct:
		w.walkStruct(v, scope)
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			w.walkFields(v.Index(i), scope)
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			w.walkFields(iter.Value(), scope)
		}
	}
}

func (w *stdlibAliasWalker) walkStruct(v reflect.Value, scope map[string]bool) {
	if v.Type() == astPosType || v.Type() == astSpanType {
		return
	}
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if !v.Type().Field(i).IsExported() {
			continue
		}
		if f.Kind() == reflect.Interface && !f.IsNil() && f.Elem().Type().Implements(astExprType) {
			w.walk(f.Elem().Interface(), scope)
			continue
		}
		if f.Kind() == reflect.Ptr && !f.IsNil() && f.Type().Implements(astExprType) {
			w.walk(f.Interface(), scope)
			continue
		}
		w.walkFields(f, scope)
	}
}

func withBoundNames(scope map[string]bool, names ...string) map[string]bool {
	out := make(map[string]bool, len(scope)+len(names))
	for k := range scope {
		out[k] = true
	}
	for _, n := range names {
		if n != "" {
			out[n] = true
		}
	}
	return out
}

func astParamNames(ps []*ast.Param) []string {
	var out []string
	for _, p := range ps {
		if p == nil {
			continue
		}
		if p.Pattern != nil {
			out = append(out, astPatternVars(p.Pattern)...)
		} else if p.Name != "" {
			out = append(out, p.Name)
		}
	}
	return out
}

func astPatternVars(p ast.Pattern) []string {
	var out []string
	var visit func(v reflect.Value)
	visit = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface, reflect.Ptr:
			if v.IsNil() {
				return
			}
			if id, ok := v.Interface().(*ast.Identifier); ok {
				out = append(out, id.Name)
				return
			}
			visit(v.Elem())
		case reflect.Struct:
			if v.Type() == astPosType || v.Type() == astSpanType {
				return
			}
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					visit(v.Field(i))
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				visit(v.Index(i))
			}
		}
	}
	if p != nil {
		visit(reflect.ValueOf(p))
	}
	return out
}
