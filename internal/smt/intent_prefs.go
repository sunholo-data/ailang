package smt

// intent_prefs.go — example-preference refinement, model extraction, and
// binder-safe SMT-LIB S-expression helpers for M-INTENT-ASSURANCE (S3).

import (
	"fmt"
	"strings"
)

// refineGapModel runs up to 4 preference-ordered queries to replace Z3's raw
// model (often zeros) with distinct, non-zero, small inputs.
func refineGapModel(s *contractSpec, b *queryBudget, baseline []ModelBinding) []ModelBinding {
	if len(s.params) == 0 {
		return baseline
	}
	tiers := buildPreferenceTiers(s)
	seen := make(map[string]bool, len(tiers))
	attempts := 0
	for _, tier := range tiers {
		if attempts >= 4 || b.remaining() == 0 {
			break
		}
		if len(tier) == 0 {
			continue
		}
		sig := strings.Join(tier, "\n")
		if seen[sig] {
			continue
		}
		seen[sig] = true
		attempts++
		if sr, err := runGapCheck(s, b, tier); err == nil && sr != nil && sr.Status == StatusCounterexample && len(sr.Model) > 0 {
			return sr.Model
		}
	}
	return baseline
}

func buildPreferenceTiers(s *contractSpec) [][]string {
	distinct := distinctParamAsserts(s)
	nonZero := nonZeroParamAsserts(s)
	posSmall := smallParamAsserts(s, true)
	anySmall := smallParamAsserts(s, false)
	realDiff := realOutputDiffAssert(s)
	combine := func(groups ...[]string) []string {
		var out []string
		for _, g := range groups {
			out = append(out, g...)
		}
		return out
	}
	return [][]string{
		combine(distinct, posSmall, realDiff),
		combine(distinct, nonZero, anySmall, realDiff),
		combine(distinct, nonZero),
		combine(nonZero, anySmall),
	}
}

func distinctParamAsserts(s *contractSpec) []string {
	limit := min(len(s.params), 6)
	var out []string
	for i := 0; i < limit; i++ {
		si := s.paramSorts[s.params[i].Name]
		if si == "" || si == "Bool" || si == unitSortName {
			continue
		}
		for j := i + 1; j < limit; j++ {
			if s.paramSorts[s.params[j].Name] == si {
				out = append(out, Assert(fmt.Sprintf("(distinct %s %s)", ParamRenamePrefix+s.params[i].Name, ParamRenamePrefix+s.params[j].Name)))
			}
		}
	}
	return out
}

func nonZeroParamAsserts(s *contractSpec) []string {
	var out []string
	for _, p := range s.params {
		sym := ParamRenamePrefix + p.Name
		switch sort := s.paramSorts[p.Name]; {
		case sort == "Int":
			out = append(out, Assert(fmt.Sprintf("(distinct %s 0)", sym)))
		case sort == bv64Sort:
			out = append(out, Assert(fmt.Sprintf("(distinct %s #x0000000000000000)", sym)))
		case sort == "Real":
			out = append(out, Assert(fmt.Sprintf("(distinct %s 0.0)", sym)))
		case sort == "String":
			out = append(out, Assert(fmt.Sprintf("(distinct %s \"\")", sym)))
		case strings.HasPrefix(sort, "(Seq "):
			out = append(out, Assert(fmt.Sprintf("(>= (seq.len %s) 1)", sym)))
		}
	}
	return out
}

func smallParamAsserts(s *contractSpec, positiveOnly bool) []string {
	var out []string
	for _, p := range s.params {
		sym := ParamRenamePrefix + p.Name
		switch sort := s.paramSorts[p.Name]; {
		case sort == "Int":
			if positiveOnly {
				out = append(out, Assert(fmt.Sprintf("(and (>= %s 1) (<= %s 10))", sym, sym)))
			} else {
				out = append(out, Assert(fmt.Sprintf("(and (>= %s (- 10)) (<= %s 10))", sym, sym)))
			}
		case sort == bv64Sort:
			if positiveOnly {
				out = append(out, Assert(fmt.Sprintf("(and (bvsge %s #x0000000000000001) (bvsle %s #x000000000000000a))", sym, sym)))
			} else {
				out = append(out, Assert(fmt.Sprintf("(and (bvsge %s #xfffffffffffffff6) (bvsle %s #x000000000000000a))", sym, sym)))
			}
		case sort == "Real":
			if positiveOnly {
				out = append(out, Assert(fmt.Sprintf("(and (>= %s 1.0) (<= %s 10.0))", sym, sym)))
			} else {
				out = append(out, Assert(fmt.Sprintf("(and (>= %s (- 10.0)) (<= %s 10.0))", sym, sym)))
			}
		case sort == "String":
			out = append(out, Assert(fmt.Sprintf("(and (>= (str.len %s) 1) (<= (str.len %s) 8))", sym, sym)))
		case strings.HasPrefix(sort, "(Seq "):
			out = append(out, Assert(fmt.Sprintf("(and (>= (seq.len %s) 1) (<= (seq.len %s) 3))", sym, sym)))
		}
	}
	return out
}

func realOutputDiffAssert(s *contractSpec) []string {
	if s.resultSort != "Real" {
		return nil
	}
	return []string{Assert(fmt.Sprintf("(or (>= (- %s %s) 1.0) (>= (- %s %s) 1.0))", intentR1Sym, intentR2Sym, intentR2Sym, intentR1Sym))}
}

func isSimpleVariantSort(resultSort, declScript string) bool {
	if resultSort == "" || strings.HasPrefix(resultSort, "(") {
		return false
	}
	switch resultSort {
	case "Int", "Real", "Bool", "String", unitSortName:
		return false
	}
	exprs, err := ParseSExprs(declScript)
	if err != nil {
		return false
	}
	for _, e := range exprs {
		if e.Head() == "declare-datatype" && len(e.List) == 3 && e.List[1].Atom == resultSort {
			ctors := e.List[2]
			if !ctors.IsList || len(ctors.List) == 0 {
				return false
			}
			for _, c := range ctors.List {
				if c.IsList && len(c.List) > 1 {
					return false
				}
			}
			return true
		}
	}
	return false
}

func chooseDistinctAlternative(codeReturns, fixedVal, r1Text, r2Text, resultSort string) string {
	candidates := []string{fixedVal, r2Text, r1Text}
	if resultSort == "Real" {
		for _, c := range candidates {
			if c != "" && c != codeReturns && !decimalsCloseWithin1Pct(codeReturns, c) {
				return c
			}
		}
	}
	for _, c := range candidates {
		if c != "" && c != codeReturns {
			return c
		}
	}
	return r2Text
}

func extractModelInputs(s *contractSpec, model []ModelBinding) (map[string]string, []WitnessArg) {
	inputs := make(map[string]string, len(s.params))
	if args, err := witnessArgs(s.params, model, s.rawDeclScript); err == nil && len(args) == len(s.params) {
		for _, a := range args {
			inputs[a.Name] = a.Text
		}
		return inputs, args
	}
	dtors := datatypeConstructors(s.rawDeclScript)
	byName := make(map[string]ModelBinding, len(model))
	for _, b := range model {
		byName[b.Name] = b
	}
	for _, p := range s.params {
		b, exists := byName[ParamRenamePrefix+p.Name]
		if !exists {
			continue
		}
		if b.Term != nil {
			if sorts, err := ParseSExprs(b.Sort); err == nil && len(sorts) == 1 {
				if rendered, ok := formatModelTerm(expandModelLets(b.Term, nil), sorts[0], dtors); ok {
					inputs[p.Name] = rendered
					continue
				}
			}
		}
		inputs[p.Name] = b.Value
	}
	return inputs, nil
}

func formatNamedBinding(model []ModelBinding, sym, sortStr, declScript string) string {
	dtors := datatypeConstructors(declScript)
	for _, b := range model {
		if b.Name != sym {
			continue
		}
		s := b.Sort
		if s == "" {
			s = sortStr
		}
		if b.Term != nil {
			if sorts, err := ParseSExprs(s); err == nil && len(sorts) == 1 {
				if rendered, ok := formatModelTerm(expandModelLets(b.Term, nil), sorts[0], dtors); ok {
					return rendered
				}
			}
		}
		return b.Value
	}
	return ""
}

// substSExpr replaces free occurrences of symbol from with replacement to,
// respecting shadowing binders in let, forall, exists, and match.
func substSExpr(e *SExpr, from, to string) *SExpr {
	if e == nil {
		return nil
	}
	replacement := &SExpr{Atom: to, Original: to}
	if parsed, err := ParseSExprs(to); err == nil && len(parsed) == 1 {
		replacement = parsed[0]
	}
	return substSExprNode(e, from, replacement)
}

func substSExprNode(e *SExpr, from string, to *SExpr) *SExpr {
	if e == nil {
		return nil
	}
	if !e.IsList {
		if e.Str == nil && e.Atom == from {
			return to
		}
		return e
	}
	head := e.Head()
	switch {
	case (head == "let" || head == "forall" || head == "exists") && len(e.List) == 3 && e.List[1].IsList:
		shadowed := false
		newBindings := &SExpr{IsList: true, List: make([]*SExpr, len(e.List[1].List))}
		for i, b := range e.List[1].List {
			if b.IsList && len(b.List) == 2 && !b.List[0].IsList {
				if b.List[0].Atom == from {
					shadowed = true
				}
				if head == "let" {
					newBindings.List[i] = &SExpr{IsList: true, List: []*SExpr{b.List[0], substSExprNode(b.List[1], from, to)}}
					continue
				}
			}
			newBindings.List[i] = b
		}
		body := e.List[2]
		if !shadowed {
			body = substSExprNode(body, from, to)
		}
		return &SExpr{IsList: true, List: []*SExpr{e.List[0], newBindings, body}}
	case head == "match" && len(e.List) == 3 && e.List[2].IsList:
		scrut := substSExprNode(e.List[1], from, to)
		newArms := &SExpr{IsList: true, List: make([]*SExpr, len(e.List[2].List))}
		for i, arm := range e.List[2].List {
			if arm.IsList && len(arm.List) == 2 {
				pat, shadowed := arm.List[0], false
				if !pat.IsList && pat.Atom == from {
					shadowed = true
				} else if pat.IsList {
					for _, pv := range pat.List[1:] {
						if !pv.IsList && pv.Atom == from {
							shadowed = true
							break
						}
					}
				}
				armBody := arm.List[1]
				if !shadowed {
					armBody = substSExprNode(armBody, from, to)
				}
				newArms.List[i] = &SExpr{IsList: true, List: []*SExpr{pat, armBody}}
			} else {
				newArms.List[i] = arm
			}
		}
		return &SExpr{IsList: true, List: []*SExpr{e.List[0], scrut, newArms}}
	}
	out := &SExpr{IsList: true, List: make([]*SExpr, len(e.List))}
	for i, child := range e.List {
		out.List[i] = substSExprNode(child, from, to)
	}
	return out
}

func sexpContainsSymbol(e *SExpr, sym string) bool {
	if e == nil {
		return false
	}
	if !e.IsList {
		return e.Str == nil && e.Atom == sym
	}
	for _, c := range e.List {
		if sexpContainsSymbol(c, sym) {
			return true
		}
	}
	return false
}

func sexpContainsPrefix(e *SExpr, prefix string) bool {
	if e == nil {
		return false
	}
	if !e.IsList {
		return e.Str == nil && strings.HasPrefix(e.Atom, prefix)
	}
	for _, c := range e.List {
		if sexpContainsPrefix(c, prefix) {
			return true
		}
	}
	return false
}
