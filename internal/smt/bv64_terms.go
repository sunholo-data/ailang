package smt

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

var bitwiseSMTOps = map[string]string{
	"bitwiseAnd_Int": "bvand", "bitwiseXor_Int": "bvxor", "bitwiseOr_Int": "bvor",
	"bitwiseNot_Int": "bvnot", "shiftLeft_Int": "bvshl", "shiftRight_Int": "bvashr",
	"shiftRightLogical_Int": "bvlshr",
}

func isBitwiseBuiltin(name string) bool { return bitwiseSMTOps[name] != "" }

var bv64Ordering = map[string]string{
	"<": "bvslt", "<=": "bvsle", ">": "bvsgt", ">=": "bvsge",
}

func bv64Literal(v int64) string { return fmt.Sprintf("#x%016x", uint64(v)) }

func encodeBitwise(app *core.App, name string, args []core.CoreExpr) (string, error) {
	if currentIntEncoding() != encodeBV64 {
		return "", unsupportedBuiltinApplication{name, app}
	}
	op := bitwiseSMTOps[name]
	if op == "bvshl" || op == "bvashr" || op == "bvlshr" {
		return encodeBV64Shift(op, args)
	}
	return encodeBuiltinOp(op, args)
}

func checkBV64Datatypes(adts map[string][]ADTVariant, opts EncodeFunctionOpts) error {
	for _, variants := range adts {
		for _, v := range variants {
			for _, f := range v.Fields {
				if slices.Contains(sortSymbols(f.Sort), "Int") {
					return errBV64ScalarOnly
				}
			}
		}
	}
	for _, record := range opts.RecordTypeAliases {
		if carriesInt(record, false) {
			return errBV64ScalarOnly
		}
	}
	for _, decl := range opts.ExtraDeclarations {
		if datatypeSortReferences(datatypeBodyOfDecl(decl))["Int"] {
			return errBV64ScalarOnly
		}
	}
	return nil
}

func datatypeBodyOfDecl(decl string) string {
	parts := smtListParts(decl)
	if len(parts) == 3 && parts[0] == "declare-datatype" {
		return parts[2]
	}
	return ""
}

// carriesInt checks type arguments and anonymous fields which are not always
// represented by a surface declaration (for example a local list literal).
func carriesInt(t types.Type, nested bool) bool {
	switch ty := t.(type) {
	case *types.TCon:
		return nested && ty.Name == "int"
	case *types.TRecord:
		for _, field := range ty.Fields {
			if carriesInt(field, true) {
				return true
			}
		}
	case *types.TList:
		return carriesInt(ty.Element, true)
	case *types.TTuple:
		for _, element := range ty.Elements {
			if carriesInt(element, true) {
				return true
			}
		}
	case *types.TApp:
		for _, arg := range ty.Args {
			if carriesInt(arg, true) {
				return true
			}
		}
	}
	return false
}

func checkBV64Expression(expr core.CoreExpr) error {
	if typ, ok := activeADTContext.ti.GetForExpr(expr); ok && carriesInt(typ, false) {
		return errBV64ScalarOnly
	}
	return nil
}

func bv64ModelSort(sort *SExpr) bool {
	return sort.IsList && sort.String() == bv64Sort
}

func modelBV64(term *SExpr) (int64, error) {
	atom, base := term.Atom, 16
	switch {
	case strings.HasPrefix(atom, "#x") && len(atom) == 18:
		atom = atom[2:]
	case strings.HasPrefix(atom, "#b") && len(atom) == 66:
		atom, base = atom[2:], 2
	case term.Head() == "_" && len(term.List) == 3 && strings.HasPrefix(term.List[1].Atom, "bv") && term.List[2].Atom == "64":
		atom, base = term.List[1].Atom[2:], 10
	default:
		return 0, fmt.Errorf("unsupported 64-bit bitvector model value %s", term)
	}
	value, err := strconv.ParseUint(atom, base, 64)
	if err != nil {
		return 0, err
	}
	// Two's complement: the top bit carries the sign, the low 63 bits the
	// offset from zero (or from MinInt64 when the sign bit is set).
	low := int64(value & math.MaxInt64)
	if value>>63 == 1 {
		return math.MinInt64 + low, nil
	}
	return low, nil
}

func bv64ModeUnsupported(op string) error {
	return fmt.Errorf("%w: %s has no scalar BV64 encoding", ErrUnsupportedConstruct, op)
}

// bvsdiv and bvsrem match Go on nonzero divisors. Where the runtime
// traps, retain an unconstrained result as the Int encoder does, and mark
// a resulting model for witness checking instead of claiming a violation.
func encodeBV64Division(op, left, right string) (string, error) {
	symbol := "$ail.bv_div_zero"
	if op == "bvsrem" {
		symbol = "$ail.bv_rem_zero"
	}
	decl := fmt.Sprintf("(declare-fun %s (%s) %s)", symbol, bv64Sort, bv64Sort)
	if err := useUninterpreted(symbol, decl); err != nil {
		return "", err
	}
	return fmt.Sprintf("(let (($ail_n %s) ($ail_d %s)) (ite (= $ail_d %s) (%s $ail_n) (%s $ail_n $ail_d)))",
		left, right, bv64Literal(0), symbol, op), nil
}

func bv64IntBuiltinOp(op string) string {
	switch op {
	case smtIntDivTrunc:
		return "bvsdiv"
	case smtIntModTrunc:
		return "bvsrem"
	}
	if signed := bv64Ordering[op]; signed != "" {
		return signed
	}
	return op
}

// SMT sequence/string theories keep their native Int indexes and lengths.
// Convert only where those terms cross to or from a scalar AILANG int.
func ailangIntToSMTInt(term string) string {
	if currentIntEncoding() != encodeBV64 {
		return term
	}
	return fmt.Sprintf("(let (($ail_signed %s)) (ite (bvslt $ail_signed %s) (- (bv2int $ail_signed) 18446744073709551616) (bv2int $ail_signed)))",
		term, bv64Literal(0))
}

func smtIntToAILANGInt(term string) string {
	if currentIntEncoding() == encodeBV64 {
		return fmt.Sprintf("((_ int2bv 64) %s)", term)
	}
	return term
}
