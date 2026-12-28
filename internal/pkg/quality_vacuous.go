package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// VacuousContract reports one tautological or vacuous `ensures` clause on an
// exported function (PUB029).
type VacuousContract struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Function string `json:"function"`
	Reason   string `json:"reason"`
	Clause   string `json:"clause,omitempty"`
}

// String renders the finding as `file:line funcName (reason)`.
func (v VacuousContract) String() string {
	return fmt.Sprintf("%s:%d %s (%s)", v.File, v.Line, v.Function, v.Reason)
}

// lengthFuncNames lists stdlib/builtin/common names whose return value is
// mathematically guaranteed to be >= 0 for valid lists, strings, arrays, bytes.
var lengthFuncNames = map[string]bool{
	"length":       true,
	"listLen":      true,
	"strLen":       true,
	"len":          true,
	"byteLen":      true,
	"bytesLen":     true,
	"arrayLen":     true,
	"stringLength": true,
	"strLength":    true,
	"listLength":   true,
	"arrayLength":  true,
}

// AuditVacuousContractsDir discovers non-test, non-smoke .ail files under
// pkgDir and scans exported functions' `ensures` clauses for vacuous contracts.
func AuditVacuousContractsDir(pkgDir string) ([]VacuousContract, error) {
	files, err := discoverAuditSourceFiles(pkgDir)
	if err != nil {
		return nil, err
	}
	return AuditVacuousContracts(pkgDir, files)
}

// AuditVacuousContracts scans the given .ail source files for vacuous `ensures`
// clauses on exported functions. File paths in findings are normalized relative
// to pkgDir when possible.
func AuditVacuousContracts(pkgDir string, files []string) ([]VacuousContract, error) {
	var out []VacuousContract
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		shown := f
		if pkgDir != "" {
			if rel, rerr := filepath.Rel(pkgDir, f); rerr == nil {
				shown = filepath.ToSlash(rel)
			}
		}
		findings := AuditVacuousContractsSource(shown, data)
		out = append(out, findings...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Function < out[j].Function
	})
	return out, nil
}

// AuditVacuousContractsSource parses a single source file and returns any
// vacuous `ensures` clauses found on exported functions. Unparseable files
// return nil so PUB000 remains the single compile diagnostic.
func AuditVacuousContractsSource(file string, src []byte) []VacuousContract {
	l := lexer.New(string(src), file)
	p := parser.New(l)
	program := p.Parse()
	if program == nil || len(p.Errors()) > 0 || program.File == nil {
		return nil
	}
	var out []VacuousContract
	for _, stmt := range program.File.Funcs {
		if stmt == nil || !stmt.IsExport {
			continue
		}
		for _, prop := range stmt.Properties {
			if prop == nil || prop.Kind != ast.EnsuresKind || prop.Expr == nil {
				continue
			}
			if reason := vacuousReason(prop.Expr); reason != "" {
				line := prop.Pos.Line
				if line == 0 {
					line = prop.Expr.Position().Line
				}
				if line == 0 {
					line = stmt.Pos.Line
				}
				out = append(out, VacuousContract{
					File:     file,
					Line:     line,
					Function: stmt.Name,
					Reason:   reason,
					Clause:   prop.Expr.String(),
				})
			}
		}
	}
	return out
}

// vacuousReason returns a short explanation if expr is a tautological or
// vacuous postcondition, or "" if it expresses a meaningful constraint.
func vacuousReason(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Literal:
		if e.Kind == ast.BoolLit {
			if b, ok := e.Value.(bool); ok && b {
				return "bare true"
			}
		}
	case *ast.UnaryOp:
		if e.Op == "!" || e.Op == "not" {
			if isBoolLiteral(e.Expr, false) {
				return "negation of false"
			}
		}
	case *ast.FuncCall:
		if ident, ok := e.Func.(*ast.Identifier); ok && ident.Name == "not" && len(e.Args) == 1 {
			if isBoolLiteral(e.Args[0], false) {
				return "negation of false"
			}
		}
	case *ast.BinaryOp:
		return vacuousBinaryOp(e)
	case *ast.Match:
		return vacuousMatch(e)
	case *ast.If:
		lr := vacuousReason(e.Then)
		rr := vacuousReason(e.Else)
		if lr != "" && rr != "" {
			return fmt.Sprintf("both if branches vacuous (%s; %s)", lr, rr)
		}
	case *ast.Block:
		if len(e.Exprs) > 0 {
			return vacuousReason(e.Exprs[len(e.Exprs)-1])
		}
	}
	return ""
}

func vacuousBinaryOp(e *ast.BinaryOp) string {
	switch e.Op {
	case "==":
		if samePureExpr(e.Left, e.Right) {
			return fmt.Sprintf("reflexive equality (%s == %s)", e.Left, e.Right)
		}
	case ">=":
		if isLengthCall(e.Left) && isIntLiteral(e.Right, 0) {
			return fmt.Sprintf("always-true length bound (%s >= 0)", e.Left)
		}
	case "<=":
		if isIntLiteral(e.Left, 0) && isLengthCall(e.Right) {
			return fmt.Sprintf("always-true length bound (0 <= %s)", e.Right)
		}
	case ">":
		if isLengthCall(e.Left) && isIntLiteral(e.Right, -1) {
			return fmt.Sprintf("always-true length bound (%s > -1)", e.Left)
		}
	case "<":
		if isIntLiteral(e.Left, -1) && isLengthCall(e.Right) {
			return fmt.Sprintf("always-true length bound (-1 < %s)", e.Right)
		}
	case "&&":
		lr := vacuousReason(e.Left)
		rr := vacuousReason(e.Right)
		if lr != "" && rr != "" {
			return fmt.Sprintf("all conjuncts vacuous (%s; %s)", lr, rr)
		}
	case "||":
		if lr := vacuousReason(e.Left); lr != "" {
			return fmt.Sprintf("tautological disjunction (%s)", lr)
		}
		if rr := vacuousReason(e.Right); rr != "" {
			return fmt.Sprintf("tautological disjunction (%s)", rr)
		}
	}
	return ""
}

func vacuousMatch(m *ast.Match) string {
	if len(m.Cases) == 0 {
		return ""
	}
	hasOkVacuous := false
	for _, c := range m.Cases {
		if c == nil || c.Body == nil {
			return ""
		}
		if vacuousReason(c.Body) == "" {
			return ""
		}
		if cp, ok := c.Pattern.(*ast.ConstructorPattern); ok && cp.Name == "Ok" {
			hasOkVacuous = true
		}
	}
	if hasOkVacuous {
		return "Ok(_) => true with no meaningful postcondition on Ok value"
	}
	return "all match arms vacuous"
}

func isBoolLiteral(expr ast.Expr, want bool) bool {
	lit, ok := expr.(*ast.Literal)
	if !ok || lit.Kind != ast.BoolLit {
		return false
	}
	b, ok := lit.Value.(bool)
	return ok && b == want
}

func isIntLiteral(expr ast.Expr, want int64) bool {
	switch e := expr.(type) {
	case *ast.Literal:
		if e.Kind != ast.IntLit {
			return false
		}
		v, ok := e.Value.(int64)
		return ok && v == want
	case *ast.UnaryOp:
		if e.Op == "-" {
			if lit, ok := e.Expr.(*ast.Literal); ok && lit.Kind == ast.IntLit {
				if v, ok := lit.Value.(int64); ok && -v == want {
					return true
				}
			}
		}
	}
	return false
}

func isLengthCall(expr ast.Expr) bool {
	call, ok := expr.(*ast.FuncCall)
	if !ok || len(call.Args) != 1 {
		return false
	}
	switch fn := call.Func.(type) {
	case *ast.Identifier:
		return lengthFuncNames[fn.Name]
	case *ast.RecordAccess:
		return lengthFuncNames[fn.Field]
	}
	return false
}

func samePureExpr(a, b ast.Expr) bool {
	if a == nil || b == nil {
		return false
	}
	switch x := a.(type) {
	case *ast.Identifier:
		y, ok := b.(*ast.Identifier)
		return ok && x.Name == y.Name
	case *ast.Literal:
		y, ok := b.(*ast.Literal)
		if !ok || x.Kind != y.Kind || x.Kind == ast.FloatLit {
			return false
		}
		return fmt.Sprintf("%v", x.Value) == fmt.Sprintf("%v", y.Value)
	case *ast.RecordAccess:
		y, ok := b.(*ast.RecordAccess)
		return ok && x.Field == y.Field && samePureExpr(x.Record, y.Record)
	case *ast.FuncCall:
		y, ok := b.(*ast.FuncCall)
		if !ok || len(x.Args) != len(y.Args) || !samePureExpr(x.Func, y.Func) {
			return false
		}
		for i := range x.Args {
			if !samePureExpr(x.Args[i], y.Args[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// discoverAuditSourceFiles lists non-test, non-smoke .ail files under pkgDir.
func discoverAuditSourceFiles(pkgDir string) ([]string, error) {
	var files []string
	err := filepath.Walk(pkgDir, SkipVanished(pkgDir, func(path string, fi os.FileInfo, werr error) error {
		if werr != nil {
			return werr
		}
		if fi.IsDir() {
			name := fi.Name()
			if path != pkgDir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" || name == "tests") {
				return filepath.SkipDir
			}
			return nil
		}
		name := fi.Name()
		if !strings.HasSuffix(name, ".ail") || strings.HasSuffix(name, "_test.ail") || name == SmokeFile || IsNamedTestBodyFile(name) {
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
