package smt

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/verification"
)

type intEncodingMode uint8

const (
	encodeInt intEncodingMode = iota
	encodeBV64
	bv64Sort = "(_ BitVec 64)"
)

func currentIntEncoding() intEncodingMode {
	if activeADTContext != nil {
		return activeADTContext.intEncoding
	}
	return encodeInt
}

type unsupportedBuiltinApplication struct {
	name string
	app  *core.App
}

func (e unsupportedBuiltinApplication) Error() string {
	return fmt.Sprintf("%v: unsupported application: %s", ErrUnsupportedConstruct, e.app)
}

func (unsupportedBuiltinApplication) Unwrap() error { return ErrUnsupportedConstruct }

type contractClauseError struct {
	clause string
	err    error
}

func (e contractClauseError) Error() string {
	return fmt.Sprintf("cannot encode %s clause: %v", e.clause, e.err)
}

func (e contractClauseError) Unwrap() error { return e.err }

func bitwiseApplicationFailure(err error) bool {
	var app unsupportedBuiltinApplication
	return errors.As(err, &app) && isBitwiseBuiltin(app.name)
}

func retryBV64Contract(err error) bool {
	var clause contractClauseError
	return errors.As(err, &clause) && bitwiseApplicationFailure(clause.err)
}

// Recheck the body only when the pre-check's bitwise rejection is what would
// have skipped the goal. Keep other gates, including bounded recursion.
func bodyBV64Mode(rejections []SMTRejectionReason) intEncodingMode {
	if len(rejections) == 1 && isBitwiseBuiltin(rejections[0].builtin) {
		return encodeBV64
	}
	return encodeInt
}

func encodeGoal(funcName string, params []FunctionParam, body core.CoreExpr, returnSort string, meta *core.DeclMeta, adts map[string][]ADTVariant, opts EncodeFunctionOpts) (*EncodeResult, error) {
	result, err := EncodeFunction(funcName, params, body, returnSort, meta, adts, opts)
	if opts.intEncoding == encodeInt && retryBV64Contract(err) {
		opts.intEncoding = encodeBV64
		return EncodeFunction(funcName, params, body, returnSort, meta, adts, opts)
	}
	return result, err
}

func (mode intEncodingMode) unencodableBuiltin(name string) bool {
	return isUnencodableBuiltin(name) && !(mode == encodeBV64 && isBitwiseBuiltin(name))
}

func applicableRejections(rejections []SMTRejectionReason, recursiveDepth int, typed, admitUncontracted bool) []SMTRejectionReason {
	return slices.DeleteFunc(rejections, func(r SMTRejectionReason) bool {
		return (r.Code == RejectRecursive && recursiveDepth > 0) ||
			(r.Code == RejectDeepPatterns && typed) ||
			(r.Code == RejectNoContracts && admitUncontracted)
	})
}

var errBV64ScalarOnly = fmt.Errorf("%w: bitwise operator in a goal with int-carrying datatypes (BV64 mode is scalar-only)", ErrUnsupportedConstruct)

func (mode intEncodingMode) scalarSort(sort string) (string, error) {
	if mode != encodeBV64 {
		return sort, nil
	}
	if sort == "Int" {
		return bv64Sort, nil
	}
	if slices.Contains(sortSymbols(sort), "Int") {
		return "", errBV64ScalarOnly
	}
	return sort, nil
}

func (enc *EncodeResult) isBV64Timeout(result VerifyResult) bool {
	return enc.intEncoding == encodeBV64 && result.ReasonCode == verification.SolverTimeout
}

func (enc *EncodeResult) goalNumericModel(model verification.NumericModel) verification.NumericModel {
	if enc.intEncoding == encodeBV64 {
		model.IntSort = "BitVec64"
	}
	return model
}
