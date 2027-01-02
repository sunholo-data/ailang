package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

// Static performance quality checks (M-REGISTRY-PERF-QUALITY-GATES: PUB032
// refusal breakdown, PUB040 linear non-tail self-recursion, PUB041 quadratic
// loop accumulators + pipeline perf warnings, PUB042 unbounded effectful
// recursion). All checks are deterministic and execute zero package code.

// PerfFinding records one static performance finding (PUB040–PUB042).
type PerfFinding struct {
	Code     string `json:"code"` // "PUB040" | "PUB041" | "PUB042"
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Function string `json:"function,omitempty"`
	Reason   string `json:"reason"`
}

// String renders the finding concisely for human and badge text.
func (p PerfFinding) String() string {
	loc := p.File
	if loc != "" && p.Line > 0 {
		loc = fmt.Sprintf("%s:%d", loc, p.Line)
	}
	switch {
	case loc != "" && p.Function != "":
		return fmt.Sprintf("%s %s (%s)", loc, p.Function, p.Reason)
	case p.Function != "":
		return fmt.Sprintf("%s (%s)", p.Function, p.Reason)
	case loc != "":
		return fmt.Sprintf("%s (%s)", loc, p.Reason)
	default:
		return p.Reason
	}
}

// PerfInputs supplies static performance findings to BuildQualityReport.
// Nil means performance analysis was skipped with zero overhead.
type PerfInputs struct {
	NonTailLinear   []PerfFinding
	QuadraticLoops  []PerfFinding
	PipelineWarns   []PerfFinding
	UnboundedEffect []PerfFinding
}

// PerfSection is the serialized static performance section of QualityReport.
type PerfSection struct {
	Source          string        `json:"source"`
	NonTailLinear   []PerfFinding `json:"non_tail_linear,omitempty"`
	QuadraticLoops  []PerfFinding `json:"quadratic_loops,omitempty"`
	PipelineWarns   []PerfFinding `json:"pipeline_warnings,omitempty"`
	UnboundedEffect []PerfFinding `json:"unbounded_effect_recursion,omitempty"`
}

var (
	kernelLinePrefixRe = regexp.MustCompile(`^line \d+:\s*`)
	kernelReasonTagRe  = regexp.MustCompile(`^([A-Z0-9_]+)\s+\((\d+)\):`)
)

// classifyKernelRefusal maps a raw internal/kernel refusal string to a stable,
// concise refusal category tag for PUB032 aggregation.
func classifyKernelRefusal(raw string) string {
	s := strings.TrimSpace(kernelLinePrefixRe.ReplaceAllString(strings.TrimSpace(raw), ""))
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "lambda") ||
		strings.Contains(lower, "local recursive function") ||
		strings.Contains(lower, "local function") ||
		strings.Contains(lower, "function argument") ||
		strings.Contains(lower, "closure"):
		return "CLOSURE"
	case strings.Contains(lower, "empty record") ||
		strings.Contains(lower, "record") ||
		strings.HasPrefix(lower, "an update of") ||
		strings.Contains(lower, "has no field") ||
		strings.Contains(lower, "field that no value has"):
		return "RECORD"
	case strings.Contains(lower, "recursive type"):
		return "RECURSIVE_TYPE"
	case strings.Contains(lower, "budget or an effect mode"):
		return "EFFECT_MODE"
	case strings.Contains(lower, "does not lower to bytecode"):
		return "EVAL_ONLY"
	case strings.Contains(lower, "is a value, not a function"):
		return "TOP_LEVEL_VALUE"
	case strings.HasPrefix(lower, "calls "):
		return "CALL_REFUSED"
	case strings.Contains(lower, "option") ||
		strings.Contains(lower, "constructor") ||
		strings.Contains(lower, "adt"):
		return "ADT"
	case strings.Contains(lower, "too large") ||
		strings.Contains(lower, "too many values") ||
		strings.Contains(lower, "at most"):
		return "SIZE_LIMIT"
	case strings.Contains(lower, "operator") ||
		strings.Contains(lower, "comparison") ||
		strings.HasPrefix(lower, "minus "):
		return "UNSUPPORTED_OP"
	case strings.Contains(lower, "mutual") || strings.Contains(lower, "call each other in tail position"):
		return "MUTUAL_TAIL_CALL"
	case s == "":
		return "UNKNOWN"
	default:
		return "OTHER"
	}
}

func shortKernelFuncName(canonical string) string {
	if idx := strings.LastIndex(canonical, "."); idx >= 0 && idx+1 < len(canonical) {
		return canonical[idx+1:]
	}
	return canonical
}

// SummarizeKernelRefusals aggregates per-function kernel refusal reasons into
// deterministic, count-sorted summary lines such as:
// "CLOSURE (3): integrate, rk4Solve, rk4Step".
func SummarizeKernelRefusals(refused map[string]string) []string {
	if len(refused) == 0 {
		return nil
	}
	groups := make(map[string][]string)
	for fnName, rawReason := range refused {
		tag := classifyKernelRefusal(rawReason)
		groups[tag] = append(groups[tag], shortKernelFuncName(fnName))
	}
	type entry struct {
		tag   string
		funcs []string
	}
	entries := make([]entry, 0, len(groups))
	for tag, fns := range groups {
		sort.Strings(fns)
		entries = append(entries, entry{tag: tag, funcs: fns})
	}
	sort.Slice(entries, func(i, j int) bool {
		if len(entries[i].funcs) != len(entries[j].funcs) {
			return len(entries[i].funcs) > len(entries[j].funcs)
		}
		return entries[i].tag < entries[j].tag
	})

	const maxExamples = 5
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		shown := e.funcs
		suffix := ""
		if len(shown) > maxExamples {
			suffix = fmt.Sprintf(", +%d more", len(shown)-maxExamples)
			shown = shown[:maxExamples]
		}
		out = append(out, fmt.Sprintf("%s (%d): %s%s", e.tag, len(e.funcs), strings.Join(shown, ", "), suffix))
	}
	return out
}

// FormatKernelRefusalSummary renders up to maxShow grouped refusal entries into
// a compact inline summary such as "CLOSURE=3, RECORD=2".
func FormatKernelRefusalSummary(reasons []string, maxShow int) string {
	if len(reasons) == 0 {
		return ""
	}
	if maxShow <= 0 {
		maxShow = 5
	}
	limit := len(reasons)
	if limit > maxShow {
		limit = maxShow
	}
	parts := make([]string, 0, limit)
	for _, r := range reasons[:limit] {
		if m := kernelReasonTagRe.FindStringSubmatch(r); len(m) == 3 {
			parts = append(parts, fmt.Sprintf("%s=%s", m[1], m[2]))
		} else {
			parts = append(parts, r)
		}
	}
	if len(reasons) > limit {
		parts = append(parts, fmt.Sprintf("+%d more", len(reasons)-limit))
	}
	return strings.Join(parts, ", ")
}

func kernelFindings(r *QualityReport, in QualityInputs) {
	if in.KernelEligibility == nil || in.KernelEligibility.Total <= 0 {
		return
	}
	k := in.KernelEligibility
	r.Kernels = &KernelsSection{
		Source:   SourceServer,
		Eligible: k.Eligible,
		Total:    k.Total,
		Reasons:  append([]string{}, k.Reasons...),
	}
	msg := fmt.Sprintf("WASM numeric kernels: %d/%d function(s) eligible", k.Eligible, k.Total)
	if summary := FormatKernelRefusalSummary(k.Reasons, 5); summary != "" {
		msg += " — top refusals: " + summary
	}
	r.badge("PUB032", "info", msg)
}

func perfFindings(r *QualityReport, in QualityInputs) {
	if in.Perf == nil {
		return
	}
	p := in.Perf
	hasAny := len(p.NonTailLinear) > 0 || len(p.QuadraticLoops) > 0 ||
		len(p.PipelineWarns) > 0 || len(p.UnboundedEffect) > 0
	if !hasAny {
		return
	}
	r.Perf = &PerfSection{
		Source:          SourceServer,
		NonTailLinear:   append([]PerfFinding{}, p.NonTailLinear...),
		QuadraticLoops:  append([]PerfFinding{}, p.QuadraticLoops...),
		PipelineWarns:   append([]PerfFinding{}, p.PipelineWarns...),
		UnboundedEffect: append([]PerfFinding{}, p.UnboundedEffect...),
	}
	if len(p.NonTailLinear) > 0 {
		r.badge("PUB040", "info", fmt.Sprintf("%d linear non-tail self-recursive function(s): %s",
			len(p.NonTailLinear), joinPerfFindings(p.NonTailLinear, 5)))
	}
	pub041 := make([]PerfFinding, 0, len(p.QuadraticLoops)+len(p.PipelineWarns))
	pub041 = append(pub041, p.QuadraticLoops...)
	pub041 = append(pub041, p.PipelineWarns...)
	if len(pub041) > 0 {
		r.badge("PUB041", "warn", fmt.Sprintf("%d quadratic loop / pipeline perf finding(s): %s",
			len(pub041), joinPerfFindings(pub041, 5)))
	}
	if len(p.UnboundedEffect) > 0 {
		r.badge("PUB042", "info", fmt.Sprintf("%d exported recursive effectful function(s) without @limit: %s",
			len(p.UnboundedEffect), joinPerfFindings(p.UnboundedEffect, 5)))
	}
}

func joinPerfFindings(fs []PerfFinding, maxShow int) string {
	limit := len(fs)
	if limit > maxShow {
		limit = maxShow
	}
	parts := make([]string, limit)
	for i := 0; i < limit; i++ {
		parts[i] = fs[i].String()
	}
	out := strings.Join(parts, "; ")
	if len(fs) > limit {
		out += fmt.Sprintf("; +%d more", len(fs)-limit)
	}
	return out
}

// externalEffectsForPUB042 are external/I/O effects whose unbounded recursion
// risks quota exhaustion or runaway side effects (M-REGISTRY-PERF-QUALITY-GATES M4).
var externalEffectsForPUB042 = map[string]bool{
	"IO":      true,
	"Net":     true,
	"FS":      true,
	"AI":      true,
	"Process": true,
	"Stream":  true,
}

// AuditPerfSourceFilesDir discovers non-test, non-smoke .ail files under pkgDir
// and runs static AST performance audits (PUB041 quadratic loops, PUB042
// unbounded effectful recursion).
func AuditPerfSourceFilesDir(pkgDir string) (quadratic, unbounded []PerfFinding, err error) {
	files, err := discoverAuditSourceFiles(pkgDir)
	if err != nil {
		return nil, nil, err
	}
	return AuditPerfSourceFiles(pkgDir, files)
}

// AuditPerfSourceFiles scans the given .ail source files for PUB041 quadratic
// loop accumulators and PUB042 unbounded effectful recursion.
func AuditPerfSourceFiles(pkgDir string, files []string) (quadratic, unbounded []PerfFinding, err error) {
	for _, f := range files {
		data, rerr := os.ReadFile(f)
		if rerr != nil {
			return nil, nil, rerr
		}
		shown := f
		if pkgDir != "" {
			if rel, relErr := filepath.Rel(pkgDir, f); relErr == nil {
				shown = filepath.ToSlash(rel)
			}
		}
		q, u := AuditPerfSource(shown, data)
		quadratic = append(quadratic, q...)
		unbounded = append(unbounded, u...)
	}
	sortPerfFindings(quadratic)
	sortPerfFindings(unbounded)
	return quadratic, unbounded, nil
}

// AuditPerfSource parses a single .ail source file and returns PUB041 quadratic
// loop accumulator findings and PUB042 unbounded effectful recursion findings.
// Unparseable files return nil so PUB000 remains the single compile diagnostic.
func AuditPerfSource(file string, src []byte) (quadratic, unbounded []PerfFinding) {
	l := lexer.New(string(src), file)
	p := parser.New(l)
	program := p.Parse()
	if program == nil || len(p.Errors()) > 0 || program.File == nil {
		return nil, nil
	}

	for _, fn := range program.File.Funcs {
		if fn == nil || fn.IsExtern || fn.Body == nil {
			continue
		}
		if q, ok := detectQuadraticAccumulator(file, fn); ok {
			quadratic = append(quadratic, q)
		}
		if u, ok := detectUnboundedEffectfulRecursion(file, fn); ok {
			unbounded = append(unbounded, u)
		}
	}
	sortPerfFindings(quadratic)
	sortPerfFindings(unbounded)
	return quadratic, unbounded
}

func sortPerfFindings(fs []PerfFinding) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].File != fs[j].File {
			return fs[i].File < fs[j].File
		}
		if fs[i].Line != fs[j].Line {
			return fs[i].Line < fs[j].Line
		}
		if fs[i].Function != fs[j].Function {
			return fs[i].Function < fs[j].Function
		}
		return fs[i].Reason < fs[j].Reason
	})
}

func detectQuadraticAccumulator(file string, fn *ast.FuncDecl) (PerfFinding, bool) {
	if len(fn.Params) == 0 {
		return PerfFinding{}, false
	}
	paramNames := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		if p != nil {
			paramNames[i] = p.Name
		}
	}

	var found PerfFinding
	hit := false
	var walk func(e ast.Expr, letQuad map[string]string)
	walk = func(e ast.Expr, letQuad map[string]string) {
		if e == nil || hit {
			return
		}
		switch n := e.(type) {
		case *ast.FuncCall:
			if id, ok := n.Func.(*ast.Identifier); ok && id.Name == fn.Name && len(n.Args) == len(paramNames) {
				for i, arg := range n.Args {
					pName := paramNames[i]
					if pName == "" || pName == "_" {
						continue
					}
					if reason := quadraticUpdateReason(arg, pName, letQuad); reason != "" {
						line := n.Pos.Line
						if line == 0 {
							line = fn.Pos.Line
						}
						found = PerfFinding{
							Code:     "PUB041",
							File:     file,
							Line:     line,
							Function: fn.Name,
							Reason:   reason,
						}
						hit = true
						return
					}
				}
			}
			walk(n.Func, letQuad)
			for _, a := range n.Args {
				walk(a, letQuad)
			}
		case *ast.Let:
			walk(n.Value, letQuad)
			nextQuad := extendQuadEnv(letQuad, n.Name, n.Value, paramNames)
			walk(n.Body, nextQuad)
		case *ast.LetPattern:
			walk(n.Value, letQuad)
			walk(n.Body, letQuad)
		case *ast.LetRec:
			walk(n.Value, letQuad)
			walk(n.Body, letQuad)
		case *ast.Block:
			env := letQuad
			for _, ex := range n.Exprs {
				if letNode, ok := ex.(*ast.Let); ok && letNode.Body == nil {
					walk(letNode.Value, env)
					env = extendQuadEnv(env, letNode.Name, letNode.Value, paramNames)
					continue
				}
				walk(ex, env)
			}
		case *ast.If:
			walk(n.Condition, letQuad)
			walk(n.Then, letQuad)
			walk(n.Else, letQuad)
		case *ast.Match:
			walk(n.Expr, letQuad)
			for _, c := range n.Cases {
				if c != nil {
					walk(c.Guard, letQuad)
					walk(c.Body, letQuad)
				}
			}
		case *ast.BinaryOp:
			walk(n.Left, letQuad)
			walk(n.Right, letQuad)
		case *ast.UnaryOp:
			walk(n.Expr, letQuad)
		case *ast.Lambda:
			walk(n.Body, letQuad)
		case *ast.FuncLit:
			walk(n.Body, letQuad)
		case *ast.List:
			for _, el := range n.Elements {
				walk(el, letQuad)
			}
		case *ast.Array:
			for _, el := range n.Elements {
				walk(el, letQuad)
			}
		case *ast.Tuple:
			for _, el := range n.Elements {
				walk(el, letQuad)
			}
		case *ast.Record:
			for _, f := range n.Fields {
				if f != nil {
					walk(f.Value, letQuad)
				}
			}
		case *ast.RecordAccess:
			walk(n.Record, letQuad)
		case *ast.RecordUpdate:
			walk(n.Base, letQuad)
			for _, f := range n.Fields {
				if f != nil {
					walk(f.Value, letQuad)
				}
			}
		}
	}
	walk(fn.Body, nil)
	return found, hit
}

func extendQuadEnv(base map[string]string, varName string, rhs ast.Expr, params []string) map[string]string {
	if varName == "" || varName == "_" {
		return base
	}
	for _, p := range params {
		if p == "" || p == "_" {
			continue
		}
		if reason := directQuadraticUpdate(rhs, p); reason != "" {
			next := make(map[string]string, len(base)+1)
			for k, v := range base {
				next[k] = v
			}
			next[varName] = p + "\x00" + reason
			return next
		}
	}
	if base != nil {
		if _, exists := base[varName]; exists {
			next := make(map[string]string, len(base))
			for k, v := range base {
				if k != varName {
					next[k] = v
				}
			}
			return next
		}
	}
	return base
}

func quadraticUpdateReason(arg ast.Expr, paramName string, letQuad map[string]string) string {
	if r := directQuadraticUpdate(arg, paramName); r != "" {
		return r
	}
	if id, ok := arg.(*ast.Identifier); ok && letQuad != nil {
		if entry, found := letQuad[id.Name]; found {
			prefix := paramName + "\x00"
			if strings.HasPrefix(entry, prefix) {
				return strings.TrimPrefix(entry, prefix)
			}
		}
	}
	return ""
}

func directQuadraticUpdate(expr ast.Expr, paramName string) string {
	switch n := expr.(type) {
	case *ast.BinaryOp:
		if n.Op == "++" {
			if leftID, ok := n.Left.(*ast.Identifier); ok && leftID.Name == paramName {
				return fmt.Sprintf("quadratic accumulator append `%s ++ ...` in recursive call; prefer `elem :: %s` + `reverse` or `std/string.join`", paramName, paramName)
			}
		}
	case *ast.FuncCall:
		if isConcatCallee(n.Func) && len(n.Args) == 2 {
			if firstID, ok := n.Args[0].(*ast.Identifier); ok && firstID.Name == paramName {
				return fmt.Sprintf("quadratic accumulator `concat(%s, ...)` in recursive call; prefer `elem :: %s` + `reverse` or `std/string.join`", paramName, paramName)
			}
		}
	}
	return ""
}

func isConcatCallee(fn ast.Expr) bool {
	switch n := fn.(type) {
	case *ast.Identifier:
		return n.Name == "concat"
	case *ast.RecordAccess:
		return n.Field == "concat"
	default:
		return false
	}
}

func detectUnboundedEffectfulRecursion(file string, fn *ast.FuncDecl) (PerfFinding, bool) {
	if !fn.IsExport || len(fn.Effects) == 0 {
		return PerfFinding{}, false
	}
	var unbounded []string
	for _, eff := range fn.Effects {
		if eff.IsRowVar || !externalEffectsForPUB042[eff.Name] {
			continue
		}
		if eff.Budget == nil {
			unbounded = append(unbounded, eff.Name)
		}
	}
	if len(unbounded) == 0 {
		return PerfFinding{}, false
	}
	if !exprCallsName(fn.Body, fn.Name) && !exprHasSelfRecursiveLetRec(fn.Body) {
		return PerfFinding{}, false
	}
	sort.Strings(unbounded)
	return PerfFinding{
		Code:     "PUB042",
		File:     file,
		Line:     fn.Pos.Line,
		Function: fn.Name,
		Reason:   fmt.Sprintf("exported self-recursive function declares unbounded effect(s) %s without @limit", strings.Join(unbounded, ", ")),
	}, true
}

func exprHasSelfRecursiveLetRec(e ast.Expr) bool {
	if e == nil {
		return false
	}
	switch n := e.(type) {
	case *ast.LetRec:
		if exprCallsName(n.Value, n.Name) {
			return true
		}
		return exprHasSelfRecursiveLetRec(n.Value) || exprHasSelfRecursiveLetRec(n.Body)
	case *ast.Let:
		return exprHasSelfRecursiveLetRec(n.Value) || exprHasSelfRecursiveLetRec(n.Body)
	case *ast.LetPattern:
		return exprHasSelfRecursiveLetRec(n.Value) || exprHasSelfRecursiveLetRec(n.Body)
	case *ast.Block:
		for _, ex := range n.Exprs {
			if exprHasSelfRecursiveLetRec(ex) {
				return true
			}
		}
	case *ast.If:
		return exprHasSelfRecursiveLetRec(n.Condition) || exprHasSelfRecursiveLetRec(n.Then) || exprHasSelfRecursiveLetRec(n.Else)
	case *ast.Match:
		if exprHasSelfRecursiveLetRec(n.Expr) {
			return true
		}
		for _, c := range n.Cases {
			if c != nil && (exprHasSelfRecursiveLetRec(c.Guard) || exprHasSelfRecursiveLetRec(c.Body)) {
				return true
			}
		}
	case *ast.FuncCall:
		if exprHasSelfRecursiveLetRec(n.Func) {
			return true
		}
		for _, a := range n.Args {
			if exprHasSelfRecursiveLetRec(a) {
				return true
			}
		}
	case *ast.BinaryOp:
		return exprHasSelfRecursiveLetRec(n.Left) || exprHasSelfRecursiveLetRec(n.Right)
	case *ast.UnaryOp:
		return exprHasSelfRecursiveLetRec(n.Expr)
	case *ast.Lambda:
		return exprHasSelfRecursiveLetRec(n.Body)
	case *ast.FuncLit:
		return exprHasSelfRecursiveLetRec(n.Body)
	}
	return false
}

func exprCallsName(e ast.Expr, target string) bool {
	if e == nil {
		return false
	}
	switch n := e.(type) {
	case *ast.FuncCall:
		if id, ok := n.Func.(*ast.Identifier); ok && id.Name == target {
			return true
		}
		if exprCallsName(n.Func, target) {
			return true
		}
		for _, a := range n.Args {
			if exprCallsName(a, target) {
				return true
			}
		}
	case *ast.Let:
		if exprCallsName(n.Value, target) {
			return true
		}
		if n.Name == target {
			return false // shadowed
		}
		return exprCallsName(n.Body, target)
	case *ast.LetPattern:
		return exprCallsName(n.Value, target) || exprCallsName(n.Body, target)
	case *ast.LetRec:
		if n.Name == target {
			return false
		}
		return exprCallsName(n.Value, target) || exprCallsName(n.Body, target)
	case *ast.Block:
		for _, ex := range n.Exprs {
			if letNode, ok := ex.(*ast.Let); ok && letNode.Body == nil {
				if exprCallsName(letNode.Value, target) {
					return true
				}
				if letNode.Name == target {
					return false
				}
				continue
			}
			if exprCallsName(ex, target) {
				return true
			}
		}
	case *ast.If:
		return exprCallsName(n.Condition, target) || exprCallsName(n.Then, target) || exprCallsName(n.Else, target)
	case *ast.Match:
		if exprCallsName(n.Expr, target) {
			return true
		}
		for _, c := range n.Cases {
			if c != nil && (exprCallsName(c.Guard, target) || exprCallsName(c.Body, target)) {
				return true
			}
		}
	case *ast.BinaryOp:
		return exprCallsName(n.Left, target) || exprCallsName(n.Right, target)
	case *ast.UnaryOp:
		return exprCallsName(n.Expr, target)
	case *ast.Lambda:
		for _, p := range n.Params {
			if p != nil && p.Name == target {
				return false
			}
		}
		return exprCallsName(n.Body, target)
	case *ast.FuncLit:
		for _, p := range n.Params {
			if p != nil && p.Name == target {
				return false
			}
		}
		return exprCallsName(n.Body, target)
	case *ast.List:
		for _, el := range n.Elements {
			if exprCallsName(el, target) {
				return true
			}
		}
	case *ast.Array:
		for _, el := range n.Elements {
			if exprCallsName(el, target) {
				return true
			}
		}
	case *ast.Tuple:
		for _, el := range n.Elements {
			if exprCallsName(el, target) {
				return true
			}
		}
	case *ast.Record:
		for _, f := range n.Fields {
			if f != nil && exprCallsName(f.Value, target) {
				return true
			}
		}
	case *ast.RecordAccess:
		return exprCallsName(n.Record, target)
	case *ast.RecordUpdate:
		if exprCallsName(n.Base, target) {
			return true
		}
		for _, f := range n.Fields {
			if f != nil && exprCallsName(f.Value, target) {
				return true
			}
		}
	}
	return false
}
