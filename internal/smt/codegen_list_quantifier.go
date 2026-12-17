package smt

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// listQuantifierCounter generates unique SMT-LIB binder names for encoded
// list quantifiers (`all` / `any`) so nested quantifiers never capture outer
// index, sequence, or element binders.
var listQuantifierCounter int

// isDirectListQuantifier reports whether a matched HOF call should be encoded
// directly as an exact unbounded SMT sequence quantifier (`forall` / `exists`)
// rather than bounded recursive specialization.
func isDirectListQuantifier(call InlinableHOFCall) bool {
	if call.Kind != HOFAll && call.Kind != HOFAny {
		return false
	}
	if call.Lambda == nil || len(call.Lambda.Params) != 1 || call.Lambda.Body == nil {
		return false
	}
	return !containsNonQuantifierHOF(call.Lambda.Body)
}

// containsNonQuantifierHOF reports whether expr contains a matched HOF call
// other than direct `all`/`any` (e.g. map, filter, foldl, flatMap, findIndex).
// When true inside an `all`/`any` lambda body, we fall back to bounded
// specialization instead of mixing HOF specialization inside a quantifier.
func containsNonQuantifierHOF(expr core.CoreExpr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *core.App:
		if call, ok := matchHOFCall(e); ok {
			if call.Kind != HOFAll && call.Kind != HOFAny {
				return true
			}
			return containsNonQuantifierHOF(call.ListArg) || containsNonQuantifierHOF(call.Lambda.Body)
		}
		if containsNonQuantifierHOF(e.Func) {
			return true
		}
		for _, arg := range e.Args {
			if containsNonQuantifierHOF(arg) {
				return true
			}
		}
		return false
	case *core.If:
		return containsNonQuantifierHOF(e.Cond) || containsNonQuantifierHOF(e.Then) || containsNonQuantifierHOF(e.Else)
	case *core.Let:
		return containsNonQuantifierHOF(e.Value) || containsNonQuantifierHOF(e.Body)
	case *core.LetRec:
		for _, b := range e.Bindings {
			if containsNonQuantifierHOF(b.Value) {
				return true
			}
		}
		return containsNonQuantifierHOF(e.Body)
	case *core.Match:
		if containsNonQuantifierHOF(e.Scrutinee) {
			return true
		}
		for _, arm := range e.Arms {
			if containsNonQuantifierHOF(arm.Guard) || containsNonQuantifierHOF(arm.Body) {
				return true
			}
		}
		return false
	case *core.BinOp:
		return containsNonQuantifierHOF(e.Left) || containsNonQuantifierHOF(e.Right)
	case *core.UnOp:
		return containsNonQuantifierHOF(e.Operand)
	case *core.Lambda:
		return containsNonQuantifierHOF(e.Body)
	case *core.Intrinsic:
		for _, arg := range e.Args {
			if containsNonQuantifierHOF(arg) {
				return true
			}
		}
		return false
	case *core.Record:
		for _, v := range e.Fields {
			if containsNonQuantifierHOF(v) {
				return true
			}
		}
		return false
	case *core.RecordAccess:
		return containsNonQuantifierHOF(e.Record)
	case *core.List:
		for _, elem := range e.Elements {
			if containsNonQuantifierHOF(elem) {
				return true
			}
		}
		return false
	case *core.Tuple:
		for _, elem := range e.Elements {
			if containsNonQuantifierHOF(elem) {
				return true
			}
		}
		return false
	case *core.Forall:
		return containsNonQuantifierHOF(e.Lo) || containsNonQuantifierHOF(e.Hi) || containsNonQuantifierHOF(e.Body)
	default:
		return false
	}
}

// encodeListQuantifier encodes `all(\x. P(x), xs)` or `any(\x. P(x), xs)` as
// an exact unbounded sequence quantifier:
//
//	all: (forall (($lq_i Int))
//	       (=> (and (<= 0 $lq_i) (< $lq_i (seq.len xs)))
//	           (let (($lq_el (seq.nth xs $lq_i))) <Encode(P[$lq_el/x])>)))
//
//	any: (exists (($lq_i Int))
//	       (and (<= 0 $lq_i) (< $lq_i (seq.len xs))
//	            (let (($lq_el (seq.nth xs $lq_i))) <Encode(P[$lq_el/x])>)))
//
// When xs is a compound expression, it is bound once in an outer let so it is
// not duplicated between seq.len and seq.nth.
// listQuantifierSeqSort returns the SMT sequence sort for a list quantifier's
// list argument when resolvable. Falls back to the lambda's parameter type when
// the list argument is a polymorphic empty list literal `[]`.
func listQuantifierSeqSort(call InlinableHOFCall) string {
	if lt := hofExprType(call.ListArg); lt != nil {
		if s, err := MapType(lt); err == nil {
			if _, ok := seqElemSort(s); ok {
				return s
			}
		}
	}
	if call.Lambda != nil {
		if fn, ok := hofExprType(call.Lambda).(*types.TFunc2); ok && len(fn.Params) > 0 {
			if elemSort, err := MapType(fn.Params[0]); err == nil {
				return fmt.Sprintf("(Seq %s)", elemSort)
			}
		}
	}
	return ""
}

func encodeListQuantifier(call InlinableHOFCall) (string, error) {
	listSort := listQuantifierSeqSort(call)
	listSMT, err := encodeExprWithSortHint(call.ListArg, listSort)
	if err != nil {
		return "", fmt.Errorf("list quantifier list arg: %w", err)
	}

	listQuantifierCounter++
	id := listQuantifierCounter
	idxSym := fmt.Sprintf("$lq_i_%d", id)
	elemSym := fmt.Sprintf("$lq_el_%d", id)

	useSeqLet := strings.ContainsAny(listSMT, " ()\t\n")
	seqTerm := listSMT
	if useSeqLet {
		seqTerm = fmt.Sprintf("$lq_seq_%d", id)
	}

	paramName := call.Lambda.Params[0]
	previous := activeParamRenames
	local := make(map[string]string, len(previous)+1)
	for k, v := range previous {
		local[k] = v
	}
	local[paramName] = elemSym
	activeParamRenames = local
	bodySMT, facts, err := captureCallFacts(func() (string, error) {
		return EncodeExpr(call.Lambda.Body)
	})
	activeParamRenames = previous
	if err != nil {
		return "", fmt.Errorf("list quantifier body: %w", err)
	}

	guard := fmt.Sprintf("(and (<= 0 %s) (< %s (seq.len %s)))", idxSym, idxSym, seqTerm)
	elemBind := fmt.Sprintf("((%s (seq.nth %s %s)))", elemSym, seqTerm, idxSym)

	if facts != "true" {
		factExpr := fmt.Sprintf("(forall ((%s Int)) (=> %s (let %s %s)))", idxSym, guard, elemBind, facts)
		if useSeqLet {
			factExpr = fmt.Sprintf("(let ((%s %s)) %s)", seqTerm, listSMT, factExpr)
		}
		addCallFact(factExpr)
	}

	var quant string
	if call.Kind == HOFAll {
		quant = fmt.Sprintf("(forall ((%s Int)) (=> %s (let %s %s)))", idxSym, guard, elemBind, bodySMT)
	} else {
		quant = fmt.Sprintf("(exists ((%s Int)) (and (<= 0 %s) (< %s (seq.len %s)) (let %s %s)))",
			idxSym, idxSym, idxSym, seqTerm, elemBind, bodySMT)
	}
	if useSeqLet {
		return fmt.Sprintf("(let ((%s %s)) %s)", seqTerm, listSMT, quant), nil
	}
	return quant, nil
}
