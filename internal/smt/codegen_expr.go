package smt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/core"
)

// EncodeExpr translates a Core AST expression to an SMT-LIB expression string.
func EncodeExpr(expr core.CoreExpr) (string, error) {
	if expr == nil {
		return "", fmt.Errorf("nil expression")
	}

	if currentIntEncoding() == encodeBV64 {
		if err := checkBV64Expression(expr); err != nil {
			return "", err
		}
	}
	switch e := expr.(type) {
	case *core.Lit:
		return encodeLit(e)

	case *core.Var:
		// Apply parameter rename if this name refers to a function parameter.
		// Parameters are prefixed with `$p_` to avoid colliding with record
		// accessor function names (Issue 5).
		if renamed, ok := activeParamRenames[e.Name]; ok {
			return renamed, nil
		}
		if err := moduleConstantError(e.Name); err != nil {
			return "", err
		}
		if activeADTContext != nil {
			if err := unboundNameError(e.Name); err != nil {
				return "", err
			}
			return constructorSymbol(e, e.Name)
		}
		return e.Name, nil

	case *core.VarGlobal:
		// For builtins, return the builtin name (will be used as function in App)
		if e.Ref.Module == "$builtin" {
			return e.Ref.Name, nil
		}
		// Pre-encoded sentinel from contract substitution — pass through as-is.
		if e.Ref.Module == "$encoded" || e.Ref.Module == "$const" {
			return e.Ref.Name, nil
		}
		if err := moduleConstantError(e.Ref.Name); err != nil {
			return "", err
		}
		// For ADT constructors, strip make_Type_ prefix
		return constructorSymbol(e, stripConstructorPrefix(e.Ref.Name))

	case *core.App:
		return encodeApp(e)

	case *core.If:
		if activeCallFacts != nil {
			return encodeFactIf(e)
		}
		cond, err := EncodeExpr(e.Cond)
		if err != nil {
			return "", fmt.Errorf("if condition: %w", err)
		}
		then, err := EncodeExpr(e.Then)
		if err != nil {
			return "", fmt.Errorf("if then: %w", err)
		}
		els, err := EncodeExpr(e.Else)
		if err != nil {
			return "", fmt.Errorf("if else: %w", err)
		}
		return fmt.Sprintf("(ite %s %s %s)", cond, then, els), nil

	case *core.Let:
		if activeCallFacts != nil {
			return encodeFactLet(e)
		}
		return encodeLet(e)

	case *core.Match:
		if activeCallFacts != nil {
			return encodeFactMatch(e)
		}
		return encodeMatch(e)

	case *core.Intrinsic:
		// Pre-lowered intrinsic (shouldn't appear after op_lowering, but handle gracefully)
		return encodeIntrinsic(e)

	case *core.BinOp:
		return encodeBinOp(e)

	case *core.UnOp:
		return encodeUnOp(e)

	case *core.DictApp:
		return encodeDictApp(e)

	case *core.DictAbs:
		// Dictionary abstraction: transparently encode the body
		return EncodeExpr(e.Body)

	case *core.DictRef:
		// Dictionary reference: these are type class instances, skip in SMT
		return "", fmt.Errorf("%w: dictionary reference cannot be encoded directly in SMT-LIB", ErrUnsupportedConstruct)

	case *core.Lambda:
		return "", fmt.Errorf("%w: lambda expressions cannot be encoded in SMT-LIB (higher-order)", ErrUnsupportedConstruct)

	case *core.LetRec:
		return "", fmt.Errorf("%w: recursive let bindings cannot be encoded in SMT-LIB", ErrUnsupportedConstruct)

	case *core.Tuple:
		return encodeTuple(e)

	case *core.Record:
		return encodeRecord(e)

	case *core.RecordAccess:
		return encodeRecordAccess(e)

	case *core.RecordUpdate:
		return encodeRecordUpdate(e)

	case *core.List:
		return encodeList(e)

	case *core.Forall:
		return encodeForall(e)

	default:
		return "", fmt.Errorf("%w: unsupported Core expression type %T", ErrUnsupportedConstruct, expr)
	}
}

// encodeFloatLit writes a float as an SMT-LIB numeral. SMT-LIB has no
// exponent syntax, so Go's %g ("1e+09") reached Z3 as the unknown constant
// "e+09" (stapledons report, 2026-11-02). 'f' with precision -1 is the
// shortest decimal that round-trips, written positionally. A whole number
// gets ".0": a bare "1" is an Int numeral, and `(define-const result Real 1)`
// is a Z3 sort mismatch.
func encodeFloatLit(v float64) (string, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "", fmt.Errorf("float literal %v has no SMT-LIB Real encoding", v)
	}
	mag := strconv.FormatFloat(math.Abs(v), 'f', -1, 64)
	if !strings.Contains(mag, ".") {
		mag += ".0"
	}
	if v < 0 {
		return "(- " + mag + ")", nil
	}
	return mag, nil
}

// encodeLit encodes a literal value.
func encodeLit(lit *core.Lit) (string, error) {
	switch lit.Kind {
	case core.IntLit:
		v, ok := lit.Value.(int64)
		if !ok {
			return "", fmt.Errorf("IntLit with non-int64 value: %T", lit.Value)
		}
		if currentIntEncoding() == encodeBV64 {
			return bv64Literal(v), nil
		}
		if v < 0 {
			// Magnitude via uint64: -v wraps for math.MinInt64, which is a
			// writable literal (0x8000000000000000) since #1481.
			return fmt.Sprintf("(- %d)", -uint64(v)), nil
		}
		return fmt.Sprintf("%d", v), nil
	case core.FloatLit:
		v, ok := lit.Value.(float64)
		if !ok {
			return "", fmt.Errorf("FloatLit with non-float64 value: %T", lit.Value)
		}
		return encodeFloatLit(v)
	case core.BoolLit:
		v, ok := lit.Value.(bool)
		if !ok {
			return "", fmt.Errorf("BoolLit with non-bool value: %T", lit.Value)
		}
		if v {
			return "true", nil
		}
		return "false", nil
	case core.UnitLit:
		return unitConstructor, nil // the 0-tuple (tuple_sorts.go)
	case core.StringLit:
		v, ok := lit.Value.(string)
		if !ok {
			return "", fmt.Errorf("StringLit with non-string value: %T", lit.Value)
		}
		if err := checkStringLiteral(v); err != nil {
			return "", err
		}
		return encodeStringLiteral(v), nil
	default:
		return "", fmt.Errorf("unknown literal kind: %d", lit.Kind)
	}
}

// maxZ3Char is the largest code point Z3's string theory represents; AILANG
// strings go up to U+10FFFF.
const maxZ3Char = 0x2FFFF

// checkStringLiteral refuses a literal Z3 cannot represent character for
// character, so the function is skipped instead of proved about other text.
func checkStringLiteral(s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("%w: string literal %q is not valid UTF-8", ErrUnsupportedConstruct, s)
	}
	for _, ch := range s {
		if ch > maxZ3Char {
			return fmt.Errorf("%w: string literal contains U+%X, above U+%X, the largest character Z3 represents", ErrUnsupportedConstruct, ch, maxZ3Char)
		}
	}
	return nil
}

// encodeStringLiteral converts a Go string to an SMT-LIB 2.6 string literal.
// The only escapes are "" for a quote and \u{H} for a code point. Anything else
// is taken as written: Z3 reads a raw non-ASCII character as its UTF-8 bytes
// and \\ as two characters, so either one proves false lengths.
func encodeStringLiteral(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, ch := range s {
		switch {
		case ch == '"':
			b.WriteString(`""`)
		case ch == '\\' || ch < ' ' || ch > '~':
			fmt.Fprintf(&b, `\u{%x}`, ch)
		default:
			b.WriteRune(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// stripConstructorPrefix removes the Core "make_<TypeName>::" prefix (and any
// "@<module>" qualifier) from constructor factory names.
// Core represents ADT constructors as "make_Season::LOW_SEASON" but SMT-LIB uses "LOW_SEASON".
func stripConstructorPrefix(name string) string {
	if _, _, ctor, ok := core.ParseADTFactoryName(name); ok {
		return ctor
	}
	return name
}
