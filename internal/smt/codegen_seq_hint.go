package smt

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// An empty list literal carries no element type of its own, but SMT-LIB is
// monomorphically sorted: `(as seq.empty (Seq X))` fixes X at the term, and Z3
// will NOT unify it with a differently-sorted sequence. Encoding every empty
// list as `(Seq Int)` therefore produces an ill-sorted term wherever the
// expected element type is anything but int, and Z3 rejects the whole query
// with a raw sort error (ailang#689).
//
// The expected sort is available at the points where a *declared* type is
// known — a record field's sort, a function's return sort — so it is threaded
// down from there as a hint. Where no hint is available the behaviour is
// unchanged, so this can only replace an ill-sorted `(Seq Int)` with the sort
// the declaration already committed to.

// seqElemSort returns the element sort of an SMT-LIB sequence sort:
// "(Seq String)" → "String", "(Seq (Seq String))" → "(Seq String)".
// The second result is false when sort is not a sequence sort.
func seqElemSort(sort string) (string, bool) {
	s := strings.TrimSpace(sort)
	if !strings.HasPrefix(s, "(Seq ") || !strings.HasSuffix(s, ")") {
		return "", false
	}
	elem := strings.TrimSpace(s[len("(Seq ") : len(s)-1])
	if elem == "" {
		return "", false
	}
	return elem, true
}

// optionElemSort returns the payload sort of an SMT-LIB Option sort:
// "(Option Int)" → "Int", "(Option (Seq Json))" → "(Seq Json)".
// The second result is false when sort is not an Option sort.
func optionElemSort(sort string) (string, bool) {
	s := strings.TrimSpace(sort)
	if !strings.HasPrefix(s, "(Option ") || !strings.HasSuffix(s, ")") {
		return "", false
	}
	elem := strings.TrimSpace(s[len("(Option ") : len(s)-1])
	if elem == "" {
		return "", false
	}
	return elem, true
}

// encodeExprWithSortHint encodes expr exactly as EncodeExpr does, except that
// empty list literals reachable from expr are given expectedSort's element sort
// instead of the Int default. The hint propagates through the constructs that
// pass a value through unchanged (if-branches, let bodies) and into list
// elements; every other expression is delegated to EncodeExpr untouched.
//
// An empty hint, or a hint that is not a sequence sort, reproduces EncodeExpr's
// behaviour exactly.
func encodeExprWithSortHint(expr core.CoreExpr, expectedSort string) (string, error) {
	if expr == nil {
		return "", fmt.Errorf("nil expression")
	}
	if expectedSort == "" {
		return EncodeExpr(expr)
	}

	// ANF hoists every literal into a temporary, so an empty list literal is
	// never syntactically AT the site whose declared type would give it an
	// element sort. Put it back there first.
	expr = inlineEmptyListBindings(expr)

	switch e := expr.(type) {
	case *core.List:
		return encodeListWithSortHint(e, expectedSort)

	case *core.Record:
		return encodeRecordWithHint(e, expectedSort)

	case *core.Match:
		if activeCallFacts != nil {
			return encodeFactMatchHint(e, expectedSort)
		}
		return encodeMatchHint(e, expectedSort)

	case *core.If:
		if activeCallFacts != nil {
			return encodeFactIfHint(e, expectedSort)
		}
		// Both branches produce the function's value, so both inherit the hint.
		cond, err := EncodeExpr(e.Cond)
		if err != nil {
			return "", fmt.Errorf("if condition: %w", err)
		}
		then, err := encodeExprWithSortHint(e.Then, expectedSort)
		if err != nil {
			return "", fmt.Errorf("if then: %w", err)
		}
		els, err := encodeExprWithSortHint(e.Else, expectedSort)
		if err != nil {
			return "", fmt.Errorf("if else: %w", err)
		}
		return fmt.Sprintf("(ite %s %s %s)", cond, then, els), nil

	case *core.Let:
		// The let's body is the value, so it inherits the hint: an
		// `if room <= 0 then [] else take(…)` under a let otherwise typed its
		// [] as (Seq Int) whatever the declared element sort. Same binding
		// hygiene and call-facts scoping as encodeLet / encodeFactLet.
		value, err := encodeLetValueWithHint(e, expectedSort)
		if err != nil {
			return "", fmt.Errorf("let value: %w", err)
		}
		symbol := letSymbol(e.Name)
		encodeBody := func() (string, error) {
			previous := activeParamRenames
			local := make(map[string]string, len(previous)+1)
			for k, v := range previous {
				local[k] = v
			}
			local[e.Name] = symbol
			activeParamRenames = local
			defer func() { activeParamRenames = previous }()
			return encodeExprWithSortHint(e.Body, expectedSort)
		}
		if activeCallFacts == nil {
			body, err := encodeBody()
			if err != nil {
				return "", fmt.Errorf("let body: %w", err)
			}
			return fmt.Sprintf("(let ((%s %s)) %s)", symbol, value, body), nil
		}
		body, facts, err := captureCallFacts(encodeBody)
		if err != nil {
			return "", fmt.Errorf("let body: %w", err)
		}
		if facts != "true" {
			addCallFact(fmt.Sprintf("(let ((%s %s)) %s)", symbol, value, facts))
		}
		return fmt.Sprintf("(let ((%s %s)) %s)", symbol, value, body), nil

	default:
		return EncodeExpr(expr)
	}
}

// encodeListWithSortHint encodes a list literal, using expectedSort to resolve
// the element sort of an empty literal and to propagate into nested elements.
func encodeListWithSortHint(list *core.List, expectedSort string) (string, error) {
	elemSort, ok := seqElemSort(expectedSort)
	if !ok {
		// Not a sequence sort — no usable hint, so behave exactly as before.
		return encodeList(list)
	}

	if len(list.Elements) == 0 {
		return fmt.Sprintf("(as seq.empty (Seq %s))", elemSort), nil
	}

	// Non-empty: element sorts are inferable from the elements themselves, but
	// an element may ITSELF be an empty list (e.g. [[]] at list[list[string]]),
	// so the hint has to reach them too.
	encoded := make([]string, len(list.Elements))
	for i, elem := range list.Elements {
		enc, err := encodeExprWithSortHint(elem, elemSort)
		if err != nil {
			return "", fmt.Errorf("list element %d: %w", i, err)
		}
		encoded[i] = fmt.Sprintf("(seq.unit %s)", enc)
	}
	if len(encoded) == 1 {
		return encoded[0], nil
	}
	return fmt.Sprintf("(seq.++ %s)", strings.Join(encoded, " ")), nil
}

// isEmptyListLiteral reports whether expr is a literal `[]`.
func isEmptyListLiteral(expr core.CoreExpr) bool {
	l, ok := expr.(*core.List)
	return ok && len(l.Elements) == 0
}

// inlineEmptyListBindings rewrites `let x = [] in body` to `body[x := []]`
// along the ANF let-spine.
//
// The rewrite is semantically neutral: an empty list literal is a pure,
// constant, argument-free value, so substituting it for its single binding
// changes no evaluation order and duplicates no work. What it buys is
// position — after inlining, the literal sits at the record field / cons /
// element position whose declared sort can supply its element type.
//
// Shadowing is handled by SubstituteLambdaVar, which stops at any binder that
// rebinds the name.
func inlineEmptyListBindings(expr core.CoreExpr) core.CoreExpr {
	let, ok := expr.(*core.Let)
	if !ok {
		return expr
	}
	body := inlineEmptyListBindings(let.Body)
	if isEmptyListLiteral(let.Value) {
		return SubstituteLambdaVar(body, let.Name, let.Value)
	}
	if body == let.Body {
		return expr
	}
	return &core.Let{Name: let.Name, Value: let.Value, Body: body}
}

// encodeLetValue encodes a let-bound value. An empty list literal carries an
// unresolved element type (`[α]`) in Core's type info, so when ANF hoists it
// (`let $t = [] in … $other == $t …`) its sort is taken from its first binary
// use whose other operand has a known list type. Otherwise it is encoded as
// usual.
func encodeLetValue(let *core.Let) (string, error) {
	return encodeLetValueWithHint(let, "")
}

func encodeLetValueWithHint(let *core.Let, bodyExpectedSort string) (string, error) {
	if isEmptyListLiteral(let.Value) {
		if sort := emptyListSortFromUse(let.Name, let.Body); sort != "" {
			return fmt.Sprintf("(as seq.empty %s)", sort), nil
		}
	}
	if hint := letValueSortHint(let, bodyExpectedSort); hint != "" {
		return encodeExprWithSortHint(let.Value, hint)
	}
	return EncodeExpr(let.Value)
}

// letValueSortHint resolves the declared SMT sort of a let-bound expression
// from its checked type, a tail return of Var(let.Name) under bodyExpectedSort,
// or unshadowed uses of Var(let.Name) in let.Body (#2933). When ANF hoists a
// record literal into `let $tmp = {...} in Some($tmp)` (or a user writes
// `let out = {...}; out` where two loaded record aliases share the same field
// set), the use site carries the instantiated nominal sort even when the raw
// literal node in CoreTI is unannotated.
func letValueSortHint(let *core.Let, bodyExpectedSort string) string {
	if s := namedSortOfExpr(let.Value); s != "" {
		return s
	}
	if bodyExpectedSort != "" && letBodyReturnsVar(let.Body, let.Name) {
		return bodyExpectedSort
	}
	return varSortFromUse(let.Name, let.Body)
}

func namedSortOfExpr(expr core.CoreExpr) string {
	if activeADTContext != nil && activeADTContext.resultSort != "" {
		if v, ok := expr.(*core.Var); ok && v.Name == "result" {
			return activeADTContext.resultSort
		}
	}
	t := hofExprType(expr)
	if t == nil {
		return ""
	}
	if tr, ok := t.(*types.TRecord); ok && tr.TypeName == "" {
		return ""
	}
	s, err := MapType(t)
	if err != nil || strings.Contains(s, "Record_") {
		return ""
	}
	return s
}

func letBodyReturnsVar(expr core.CoreExpr, name string) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *core.Var:
		return e.Name == name
	case *core.Let:
		if e.Name == name {
			return false
		}
		return letBodyReturnsVar(e.Body, name)
	case *core.If:
		return letBodyReturnsVar(e.Then, name) || letBodyReturnsVar(e.Else, name)
	case *core.Match:
		for _, arm := range e.Arms {
			if slices.Contains(patternBinders(arm.Pattern), name) {
				continue
			}
			if letBodyReturnsVar(arm.Body, name) {
				return true
			}
		}
	}
	return false
}

func varSortFromUse(name string, body core.CoreExpr) string {
	found := ""
	var walk func(e core.CoreExpr)
	walk = func(expr core.CoreExpr) {
		if found != "" || expr == nil {
			return
		}
		switch e := expr.(type) {
		case *core.Var:
			if e.Name == name {
				found = namedSortOfExpr(e)
			}
		case *core.App:
			if s := userCallArgAnySort(e, name); s != "" {
				found = s
				return
			}
			if s := constructorArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			if len(e.Args) == 2 && isEqualityBuiltinApp(e.Func) {
				if v, ok := e.Args[0].(*core.Var); ok && v.Name == name {
					found = namedSortOfExpr(e.Args[1])
				} else if v, ok := e.Args[1].(*core.Var); ok && v.Name == name {
					found = namedSortOfExpr(e.Args[0])
				}
			}
			walk(e.Func)
			for _, a := range e.Args {
				walk(a)
			}
		case *core.DictApp:
			if len(e.Args) == 2 && (e.Method == "eq" || e.Method == "neq") {
				if v, ok := e.Args[0].(*core.Var); ok && v.Name == name {
					found = namedSortOfExpr(e.Args[1])
				} else if v, ok := e.Args[1].(*core.Var); ok && v.Name == name {
					found = namedSortOfExpr(e.Args[0])
				}
			}
			for _, a := range e.Args {
				walk(a)
			}
		case *core.BinOp:
			if e.Op == "==" || e.Op == "!=" {
				if v, ok := e.Left.(*core.Var); ok && v.Name == name {
					found = namedSortOfExpr(e.Right)
				} else if v, ok := e.Right.(*core.Var); ok && v.Name == name {
					found = namedSortOfExpr(e.Left)
				}
			}
			walk(e.Left)
			walk(e.Right)
		case *core.Let:
			walk(e.Value)
			if e.Name == name {
				return
			}
			walk(e.Body)
		case *core.Lambda:
			if slices.Contains(e.Params, name) {
				return
			}
			walk(e.Body)
		case *core.If:
			walk(e.Cond)
			walk(e.Then)
			walk(e.Else)
		case *core.Match:
			walk(e.Scrutinee)
			for _, arm := range e.Arms {
				if slices.Contains(patternBinders(arm.Pattern), name) {
					continue
				}
				walk(arm.Guard)
				walk(arm.Body)
			}
		case *core.Record:
			if info, err := recordForLiteral(e); err == nil && info != nil {
				for field, v := range e.Fields {
					if vv, ok := v.(*core.Var); ok && vv.Name == name && info.FieldSorts[field] != "" {
						found = info.FieldSorts[field]
						return
					}
				}
			}
			for _, v := range e.Fields {
				walk(v)
			}
		case *core.RecordUpdate:
			if info, err := lookupRecordForUpdate(e); err == nil && info != nil {
				for field, v := range e.Updates {
					if vv, ok := v.(*core.Var); ok && vv.Name == name && info.FieldSorts[field] != "" {
						found = info.FieldSorts[field]
						return
					}
				}
			}
			walk(e.Base)
			for _, v := range e.Updates {
				walk(v)
			}
		case *core.List:
			if elemSort, ok := seqElemSort(seqSortOf(e)); ok {
				for _, elem := range e.Elements {
					if vv, ok := elem.(*core.Var); ok && vv.Name == name {
						found = elemSort
						return
					}
				}
			}
			for _, elem := range e.Elements {
				walk(elem)
			}
		case *core.RecordAccess:
			walk(e.Record)
		case *core.UnOp:
			walk(e.Operand)
		}
	}
	walk(body)
	return found
}

func isEqualityBuiltinApp(fn core.CoreExpr) bool {
	vg, ok := fn.(*core.VarGlobal)
	if !ok || vg.Ref.Module != "$builtin" {
		return false
	}
	op := BuiltinToSMTOp[vg.Ref.Name]
	return op == "=" || op == "distinct"
}

func userCallArgAnySort(app *core.App, name string) string {
	var head string
	switch f := app.Func.(type) {
	case *core.Var:
		head = f.Name
	case *core.VarGlobal:
		head = f.Ref.Name
	default:
		return ""
	}
	sorts, ok := activeUserParamSorts[head]
	if !ok || len(sorts) != len(app.Args) {
		return ""
	}
	for i, a := range app.Args {
		if v, ok := a.(*core.Var); ok && v.Name == name {
			return sorts[i]
		}
	}
	return ""
}

// emptyListSortFromUse finds, in body, the first two-operand application with
// Var(name) as one operand and a list-typed other operand, and returns that
// list's SMT sort ("" when none is found).
func emptyListSortFromUse(name string, body core.CoreExpr) string {
	found := ""
	var walk func(e core.CoreExpr)
	sortOf := seqSortOf
	pair := func(a, b core.CoreExpr) {
		if found != "" {
			return
		}
		if v, ok := a.(*core.Var); ok && v.Name == name {
			found = sortOf(b)
		} else if v, ok := b.(*core.Var); ok && v.Name == name {
			found = sortOf(a)
		}
	}
	walk = func(expr core.CoreExpr) {
		if found != "" || expr == nil {
			return
		}
		switch e := expr.(type) {
		case *core.App:
			// A user or specialised function's argument takes its declared
			// sort, before the two-operand rule below: the [] init of
			// `_foldl_spec(xs, $t)` took the list's sort, not the accumulator's.
			if s := userCallArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			if s := constructorArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			if s := getOrElseArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			if len(e.Args) == 2 {
				pair(e.Args[0], e.Args[1])
			}
			walk(e.Func)
			for _, a := range e.Args {
				walk(a)
			}
		case *core.DictApp:
			if len(e.Args) == 2 {
				pair(e.Args[0], e.Args[1])
			}
			for _, a := range e.Args {
				walk(a)
			}
		case *core.BinOp:
			pair(e.Left, e.Right)
			walk(e.Left)
			walk(e.Right)
		case *core.Let:
			if e.Name == name {
				walk(e.Value)
				return // shadowed below
			}
			walk(e.Value)
			walk(e.Body)
		case *core.If:
			walk(e.Cond)
			walk(e.Then)
			walk(e.Else)
		case *core.Match:
			walk(e.Scrutinee)
			for _, arm := range e.Arms {
				walk(arm.Guard)
				walk(arm.Body)
			}
		case *core.Record:
			// `{cells: $t, idx: 0}`: the field's declared sort. ANF hoists the
			// [] of a foldl accumulator or state record out of the literal,
			// where encodeRecord's own field hint cannot reach it.
			found = recordFieldSortOfVar(e, name)
			for _, v := range e.Fields {
				walk(v)
			}
		case *core.RecordUpdate:
			// `{st | buf: $t}`: the updated field's declared sort.
			if info, err := lookupRecordForUpdate(e); err == nil {
				for field, v := range e.Updates {
					if vv, ok := v.(*core.Var); ok && vv.Name == name {
						if _, isSeq := seqElemSort(info.FieldSorts[field]); isSeq {
							found = info.FieldSorts[field]
							return
						}
					}
				}
			}
			walk(e.Base)
			for _, v := range e.Updates {
				walk(v)
			}
		}
	}
	walk(body)
	return found
}

// recordFieldSortOfVar is the declared sort of the field of rec whose value is
// Var(name), when rec's field set names a declared record ("" otherwise).
func recordFieldSortOfVar(rec *core.Record, name string) string {
	info, err := recordForLiteral(rec)
	if err != nil || info == nil {
		return ""
	}
	for field, v := range rec.Fields {
		if vv, ok := v.(*core.Var); ok && vv.Name == name {
			if _, isSeq := seqElemSort(info.FieldSorts[field]); isSeq {
				return info.FieldSorts[field]
			}
		}
	}
	return ""
}

// constructorFieldSeqSort is field i's sort when ctor belongs to exactly one
// declared, non-parametric ADT and that field is a sequence. An empty list
// literal in that position has no element type of its own (Core types it
// [α]), and defaulting to (Seq Int) made Z3 reject the script: JArray([])
// was an ERROR. A hoisted `let xs = [] in JArray(xs)` reaches it too, once
// inlineEmptyListBindings has put the literal back in place. A parametric
// ADT's field sort is a type parameter, so it is left to the caller's default.
func constructorFieldSeqSort(ctor string, i int) string {
	c := activeADTContext
	if c == nil {
		return ""
	}
	found := ""
	for owner, variants := range c.adts {
		for _, v := range variants {
			if v.Name != ctor {
				continue
			}
			if found != "" || len(c.params[owner]) > 0 || i >= len(v.Fields) {
				return "" // ambiguous, parametric or out of range
			}
			if _, isSeq := seqElemSort(v.Fields[i].Sort); !isSeq {
				return ""
			}
			found = v.Fields[i].Sort
		}
	}
	return found
}

// seqSortOf returns expr's SMT sequence sort from its elaborated type, or ""
// when it has none or is not a list (an empty list literal is typed [α]).
func seqSortOf(expr core.CoreExpr) string {
	if t := hofExprType(expr); t != nil {
		if s, err := MapType(t); err == nil {
			if _, isSeq := seqElemSort(s); isSeq {
				return s
			}
		}
	}
	return ""
}

// activeUserParamSorts maps each user function the current EncodeFunction can
// call to its parameters' SMT sorts ("" for one without), from the surface
// signatures. Set by EncodeFunction.
var activeUserParamSorts map[string][]string

// setUserParamSorts installs activeUserParamSorts from surface parameters and
// returns the function restoring the previous table.
func setUserParamSorts(params map[string][]FunctionParam) func() {
	previous := activeUserParamSorts
	table := make(map[string][]string, len(params))
	for name, ps := range params {
		sorts := make([]string, len(ps))
		for i, p := range ps {
			if p.Type != nil {
				if s, err := MapType(p.Type); err == nil {
					sorts[i] = s
				}
			}
		}
		table[name] = sorts
	}
	activeUserParamSorts = table
	return func() { activeUserParamSorts = previous }
}

// userCallArgSeqSort is the declared list sort of the parameter that Var(name)
// is passed as, when app calls a user function: `mkTableFull([], [], c)`,
// whose [] ANF hoisted into lets that defaulted to (Seq Int), a Z3 ERROR
// against the callee's (Seq (Seq TableCell)).
func userCallArgSeqSort(app *core.App, name string) string {
	var head string
	switch f := app.Func.(type) {
	case *core.Var:
		head = f.Name
	case *core.VarGlobal:
		head = f.Ref.Name
	default:
		return ""
	}
	sorts, ok := activeUserParamSorts[head]
	if !ok || len(sorts) != len(app.Args) {
		return ""
	}
	for i, a := range app.Args {
		if v, ok := a.(*core.Var); ok && v.Name == name {
			if _, isSeq := seqElemSort(sorts[i]); isSeq {
				return sorts[i]
			}
		}
	}
	return ""
}

// registerSpecParamSorts records a map/filter/foldl specialisation's
// parameter sorts, read from its top-level definition, so a [] passed to it
// takes the declared sort (userCallArgSeqSort).
func registerSpecParamSorts(spec SpecializationResult) {
	if activeUserParamSorts == nil {
		return
	}
	for _, decl := range spec.Declarations {
		for _, head := range []string{"(define-fun ", "(declare-fun "} {
			if !strings.HasPrefix(decl, head+functionSymbol(spec.TopLevelName)+" ") {
				continue
			}
			es, err := ParseSExprs(decl)
			if err != nil || len(es) == 0 || len(es[0].List) < 4 {
				return
			}
			var sorts []string
			for _, p := range es[0].List[2].List {
				if head == "(define-fun " && len(p.List) == 2 {
					sorts = append(sorts, p.List[1].String())
				} else if head == "(declare-fun " {
					sorts = append(sorts, p.String())
				}
			}
			activeUserParamSorts[spec.TopLevelName] = sorts
			return
		}
	}
}

// constructorArgSeqSort is the list sort of the constructor field that the
// variable name is passed as, in a constructor application app, at app's
// checked type: `Ok($t)` building a Result[[{name, answer}], DecideError]
// gives (Seq Record_answer_name). A parametric constructor has no field sort
// of its own (constructorFieldSeqSort declines it), and the [] defaulted to
// (Seq Int), a Z3 ERROR. "" when app is not a constructor application (a
// user call is userCallArgSeqSort's, and its result type has no such
// constructor).
func constructorArgSeqSort(app *core.App, name string) string {
	var ctor string
	switch f := app.Func.(type) {
	case *core.VarGlobal:
		ctor = f.Ref.Name
	case *core.Var:
		ctor = f.Name
	default:
		return ""
	}
	fields, ok := constructorFields(checkedSort(app), stripConstructorPrefix(ctor))
	if !ok || len(fields) != len(app.Args) {
		return ""
	}
	for i, a := range app.Args {
		if v, isVar := a.(*core.Var); isVar && v.Name == name {
			return fields[i].Sort
		}
	}
	return ""
}

// getOrElseArgSeqSort is the sequence sort of the default argument (arg 1) of
// std/option.getOrElse(opt, default), taken from opt's Option payload sort
// (or the call's own checked list sort). When ANF hoists `[]` out of
// `getOrElse(getArray(doc, "k"), [])`, the two-operand rule cannot match
// because arg 0 is `(Option (Seq Json))`, not `(Seq Json)`.
func getOrElseArgSeqSort(app *core.App, name string) string {
	if len(app.Args) != 2 {
		return ""
	}
	vg, ok := app.Func.(*core.VarGlobal)
	if !ok {
		return ""
	}
	if builtin, mapped := ResolveStdlibToBuiltin(vg.Ref.Module, vg.Ref.Name); !mapped || builtin != optGetOrElse {
		return ""
	}
	v, isVar := app.Args[1].(*core.Var)
	if !isVar || v.Name != name {
		return ""
	}
	if elem, ok := optionElemSort(checkedSort(app.Args[0])); ok {
		if _, isSeq := seqElemSort(elem); isSeq {
			return elem
		}
	}
	return seqSortOf(app)
}
