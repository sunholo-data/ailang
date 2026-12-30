package smt

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// encodeLet encodes a let binding as SMT-LIB let expression.
func encodeLet(let *core.Let) (string, error) {
	value, err := encodeLetValue(let)
	if err != nil {
		return "", fmt.Errorf("let value: %w", err)
	}
	// Bind under a prefixed symbol: a local named like a record accessor or a
	// declared function (`let applicable = …`) otherwise shadows that symbol
	// and Z3 rejects the reference as ambiguous (#215).
	symbol := letSymbol(let.Name)
	body, err := encodeLetRenamed(let.Body, let.Name, symbol)
	if err != nil {
		return "", fmt.Errorf("let body: %w", err)
	}
	return fmt.Sprintf("(let ((%s %s)) %s)", symbol, value, body), nil
}

// encodeMatch encodes a match expression.
// For enum ADTs: (match var ((Variant1 body1) (Variant2 body2)))
// For ADTs with fields: (match var (((Ctor field1 field2) body)))
//
// SMT-LIB match only accepts datatype constructors, and has no guards. A
// match with literal patterns (on Int/String/Bool) or with any guard goes
// through encodeMatchAsIte instead; emitting either into an SMT match is a Z3
// error for literals and silently drops the guard otherwise (unsound).
func encodeMatch(m *core.Match) (string, error) {
	return encodeMatchHint(m, "")
}

func encodeMatchHint(m *core.Match, expectedSort string) (string, error) {
	scrutinee, err := EncodeExpr(m.Scrutinee)
	if err != nil {
		return "", fmt.Errorf("match scrutinee: %w", err)
	}
	// A tuple pattern is the constructor pattern of its tuple datatype
	// (tuple_sorts.go); the nested encoder tests and binds it by accessor.
	if tm := matchWithoutTuplePatterns(m); tm != m {
		return encodeNestedMatch(tm, scrutinee, expectedSort)
	}
	for _, arm := range m.Arms {
		if needsNestedMatch(arm.Pattern) {
			return encodeNestedMatch(m, scrutinee, expectedSort)
		}
	}
	if needsIteMatch(m) {
		return encodeMatchAsIteHint(scrutinee, m.Arms, expectedSort)
	}

	scrutSort := matchScrutineeSort(m.Scrutinee)
	var arms []string
	for _, arm := range m.Arms {
		var pattern string
		if scrutSort == "" {
			pattern, err = encodePattern(arm.Pattern)
		} else {
			pattern, err = encodePatternWithSort(arm.Pattern, scrutSort)
		}
		if err != nil {
			return "", fmt.Errorf("match pattern: %w", err)
		}
		body, err := encodePatternScopedHint(arm.Body, arm.Pattern, expectedSort)
		if err != nil {
			return "", fmt.Errorf("match body: %w", err)
		}
		arms = append(arms, fmt.Sprintf("(%s %s)", pattern, body))
	}

	return fmt.Sprintf("(match %s (%s))", scrutinee, strings.Join(arms, " ")), nil
}

func matchScrutineeSort(scrut core.CoreExpr) string {
	if s := namedSortOfExpr(scrut); s != "" {
		return s
	}
	if activeADTContext != nil {
		if v, ok := scrut.(*core.Var); ok && v.Name == "result" {
			return activeADTContext.resultSort
		}
		if vg, ok := scrut.(*core.VarGlobal); ok && vg.Ref.Module == "$encoded" && vg.Ref.Name == "result" {
			return activeADTContext.resultSort
		}
	}
	return ""
}

// needsIteMatch reports whether a match must be lowered to an ite chain:
// any guarded arm, or any top-level literal pattern.
func needsIteMatch(m *core.Match) bool {
	for _, arm := range m.Arms {
		if arm.Guard != nil {
			return true
		}
		if _, ok := arm.Pattern.(*core.LitPattern); ok {
			return true
		}
	}
	return false
}

// encodeMatchAsIte lowers a match to a first-match-wins ite chain. Each arm
// contributes a test (pattern test ∧ guard) and a body; variable patterns
// bind the scrutinee with a let around both. The chain must end in an
// unguarded irrefutable arm (wildcard or variable), or unguarded `true` and
// `false` arms between them — otherwise there is no value for the
// fall-through case and the function is skipped, not encoded with an
// invented default. (Exhaustiveness is only a warning in the elaborator, so
// constructor coverage cannot be assumed here.)
func encodeMatchAsIte(scrutinee string, arms []core.MatchArm) (string, error) {
	return encodeMatchAsIteHint(scrutinee, arms, "")
}

func encodeMatchAsIteHint(scrutinee string, arms []core.MatchArm, expectedSort string) (string, error) {
	type iteArm struct{ test, body string }
	var chain []iteArm
	fallback := ""
	seenBool := map[bool]bool{}
	for _, arm := range arms {
		if lp, ok := arm.Pattern.(*core.LitPattern); ok && arm.Guard == nil {
			if b, isBool := lp.Value.(bool); isBool && seenBool[!b] {
				body, err := encodePatternScopedHint(arm.Body, arm.Pattern, expectedSort)
				if err != nil {
					return "", fmt.Errorf("match body: %w", err)
				}
				fallback = body // the other boolean value is already handled
				break
			} else if isBool {
				seenBool[b] = true
			}
		}
		test, bindVar, err := encodeIteTest(scrutinee, arm.Pattern)
		if err != nil {
			return "", err
		}
		body, err := encodePatternScopedHint(arm.Body, arm.Pattern, expectedSort)
		if err != nil {
			return "", fmt.Errorf("match body: %w", err)
		}
		if arm.Guard != nil {
			guard, err := encodePatternScoped(arm.Guard, arm.Pattern)
			if err != nil {
				return "", fmt.Errorf("match guard: %w", err)
			}
			if bindVar != "" {
				guard = fmt.Sprintf("(let ((%s %s)) %s)", bindVar, scrutinee, guard)
			}
			if test == "true" {
				test = guard
			} else {
				test = fmt.Sprintf("(and %s %s)", test, guard)
			}
		}
		if bindVar != "" {
			body = fmt.Sprintf("(let ((%s %s)) %s)", bindVar, scrutinee, body)
		}
		if test == "true" {
			fallback = body
			break // later arms are unreachable
		}
		chain = append(chain, iteArm{test, body})
	}
	if fallback == "" {
		return "", fmt.Errorf("%w: literal or guarded match without an unguarded catch-all arm", ErrUnsupportedConstruct)
	}
	out := fallback
	for i := len(chain) - 1; i >= 0; i-- {
		out = fmt.Sprintf("(ite %s %s %s)", chain[i].test, chain[i].body, out)
	}
	return out, nil
}

// nullaryConstructorTest tests value for a constructor without fields. A `match`
// takes the datatype from the value; `(_ is None)` names no datatype, and Z3
// refuses it as ambiguous once the query uses Option at two element types.
func nullaryConstructorTest(ctor, value string) string {
	return fmt.Sprintf("(match %s ((%s true) (_ false)))", value, ctor)
}

// encodeIteTest returns the SMT test for one top-level pattern ("true" for
// irrefutable patterns) and, for a variable pattern, the name to bind.
func encodeIteTest(scrutinee string, pat core.CorePattern) (test, bindVar string, err error) {
	switch p := pat.(type) {
	case *core.WildcardPattern:
		return "true", "", nil
	case *core.VarPattern:
		return "true", letSymbol(p.Name), nil
	case *core.LitPattern:
		lit, err := litPatternValue(p)
		if err != nil {
			return "", "", err
		}
		return fmt.Sprintf("(= %s %s)", scrutinee, lit), "", nil
	case *core.ConstructorPattern:
		if len(p.Args) == 0 {
			return nullaryConstructorTest(p.Name, scrutinee), "", nil
		}
	}
	return "", "", fmt.Errorf("%w: guarded match arm with pattern %T", ErrUnsupportedConstruct, pat)
}

// litPatternValue encodes a literal pattern's value the way encodeLit encodes
// the same literal in an expression (quoted strings, negative ints).
func litPatternValue(p *core.LitPattern) (string, error) {
	switch v := p.Value.(type) {
	case int64:
		return encodeLit(&core.Lit{Kind: core.IntLit, Value: v})
	case int:
		return encodeLit(&core.Lit{Kind: core.IntLit, Value: int64(v)})
	case float64:
		return encodeLit(&core.Lit{Kind: core.FloatLit, Value: v})
	case bool:
		return encodeLit(&core.Lit{Kind: core.BoolLit, Value: v})
	case string:
		return encodeLit(&core.Lit{Kind: core.StringLit, Value: v})
	}
	return "", fmt.Errorf("%w: literal pattern of type %T", ErrUnsupportedConstruct, p.Value)
}

// encodePattern encodes a Core pattern for SMT-LIB match.
func encodePattern(pat core.CorePattern) (string, error) {
	return encodePatternWithSort(pat, "")
}

func encodePatternWithSort(pat core.CorePattern, expectedSort string) (string, error) {
	if pat == nil {
		return "", fmt.Errorf("nil pattern")
	}
	switch p := pat.(type) {
	case *core.ConstructorPattern:
		if len(p.Args) == 0 {
			return p.Name, nil
		}
		fields, hasFields := constructorFields(expectedSort, p.Name)
		var argParts []string
		for i, arg := range p.Args {
			argSort := ""
			if hasFields && len(fields) == len(p.Args) {
				argSort = fields[i].Sort
			}
			encoded, err := encodePatternWithSort(arg, argSort)
			if err != nil {
				return "", err
			}
			argParts = append(argParts, encoded)
		}
		return fmt.Sprintf("(%s %s)", p.Name, strings.Join(argParts, " ")), nil
	case *core.VarPattern:
		return letSymbol(p.Name), nil
	case *core.WildcardPattern:
		// SMT-LIB uses _ as wildcard in some dialects; use a fresh variable
		return "_", nil
	case *core.LitPattern:
		// Top-level literal arms are encoded by encodeMatchAsIte; a literal
		// nested inside a constructor or record pattern has no SMT match form.
		return "", fmt.Errorf("%w: literal pattern nested inside a constructor or record pattern", ErrUnsupportedConstruct)
	case *core.RecordPattern:
		return encodeRecordPatternWithSort(p, expectedSort)
	case *core.TuplePattern:
		// Record fields bypass the tuple-to-constructor rewrite.
		return "", fmt.Errorf("%w: tuple pattern nested inside a record pattern", ErrUnsupportedConstruct)
	default:
		// Wrap the sentinel so errors.Is survives the %w wrapping chain up
		// through the unroller — the verifier classifies this as a SKIP.
		// Known constructs get a user-facing name; #757's complaint was the raw
		// Go type name leaking into output. A match with a list pattern goes
		// through encodeNestedMatch (list_patterns.go); one nested in a record
		// pattern still reaches here.
		if _, ok := pat.(*core.ListPattern); ok {
			return "", fmt.Errorf("%w: list pattern nested inside a record pattern", ErrUnsupportedConstruct)
		}
		return "", fmt.Errorf("%w: unsupported pattern type %T in SMT encoding", ErrUnsupportedConstruct, pat)
	}
}

// encodeRecordPattern encodes a record pattern for SMT-LIB match.
// Record pattern {x, y} with Point type → (mk_Point x y)
//
// The encoding:
//  1. Build a canonical key from the pattern's field names (sorted, comma-joined)
//  2. Look up the record type info via activeFieldSetToSort
//  3. Emit (mk_<SortName> field1_pattern field2_pattern ...) in alphabetical field order
//
// Nested record patterns are handled recursively via encodePattern.
func encodeRecordPatternWithSort(rp *core.RecordPattern, expectedSort string) (string, error) {
	// Look up the record type by matching field names, disambiguated by expectedSort (#2933)
	info, err := recordForPatternWithHint(rp.Fields, expectedSort)
	if err != nil {
		return "", err
	}
	if info == nil {
		names := make([]string, 0, len(rp.Fields))
		for name := range rp.Fields {
			names = append(names, name)
		}
		sort.Strings(names)
		return "", fmt.Errorf("%w: record pattern: no declared record type has fields %v", ErrUnsupportedConstruct, names)
	}

	// Encode each field's sub-pattern in alphabetical (sorted) order
	var args []string
	for _, fieldName := range info.FieldNames {
		fieldPat, ok := rp.Fields[fieldName]
		if !ok {
			// Field not present in pattern — use wildcard
			args = append(args, "_")
			continue
		}
		encoded, err := encodePatternWithSort(fieldPat, info.FieldSorts[fieldName])
		if err != nil {
			return "", fmt.Errorf("record pattern field %q: %w", fieldName, err)
		}
		args = append(args, encoded)
	}

	return fmt.Sprintf("(%s %s)", info.CtorName, strings.Join(args, " ")), nil
}
