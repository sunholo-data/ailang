package vm

import (
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/mathx"
)

// M-BYTECODE-STDLIB-BUILTINS M2: Math + type conversion builtins wired to VM.
// Transcendentals use internal/mathx so the VM returns the same bits as the
// interpreter on every architecture (#1465).

// --- Unary float→float math functions ----------------------------------------

func builtinMathSin(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_sin", mathx.Sin, args)
}
func builtinMathCos(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_cos", mathx.Cos, args)
}
func builtinMathTan(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_tan", mathx.Tan, args)
}
func builtinMathAsin(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_asin", mathx.Asin, args)
}
func builtinMathAcos(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_acos", mathx.Acos, args)
}
func builtinMathAtan(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_atan", mathx.Atan, args)
}
func builtinMathSqrt(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_sqrt", math.Sqrt, args)
}
func builtinMathExp(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_exp", mathx.Exp, args)
}
func builtinMathLog(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_log", mathx.Log, args)
}
func builtinMathLog10(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_log10", mathx.Log10, args)
}
func builtinMathSinh(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_sinh", mathx.Sinh, args)
}
func builtinMathCosh(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_cosh", mathx.Cosh, args)
}
func builtinMathTanh(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_tanh", mathx.Tanh, args)
}
func builtinMathAsinh(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_asinh", mathx.Asinh, args)
}
func builtinMathAcosh(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_acosh", mathx.Acosh, args)
}
func builtinMathAtanh(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_atanh", mathx.Atanh, args)
}
func builtinMathExpm1(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_expm1", mathx.Expm1, args)
}
func builtinMathLog1p(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_log1p", mathx.Log1p, args)
}
func builtinMathFloor(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_floor", math.Floor, args)
}
func builtinMathCeil(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_ceil", math.Ceil, args)
}
func builtinMathRound(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_round", math.Round, args)
}
func builtinMathAbsFloat(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_abs_Float", math.Abs, args)
}
func builtinMathIsInf(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloatBool("__math_isInf", func(x float64) bool { return math.IsInf(x, 0) }, args)
}
func builtinMathIsFinite(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloatBool("__math_isFinite", func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }, args)
}
func builtinMathLgamma(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_lgamma", mathx.Lgamma, args)
}
func builtinMathErf(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_erf", mathx.Erf, args)
}
func builtinMathErfc(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_erfc", mathx.Erfc, args)
}
func builtinMathLog2(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_log2", mathx.Log2, args)
}
func builtinMathCbrt(args []bytecode.Value) (bytecode.Value, error) {
	return unaryFloat("__math_cbrt", mathx.Cbrt, args)
}

// --- Binary float→float math functions ---------------------------------------

func builtinMathAtan2(args []bytecode.Value) (bytecode.Value, error) {
	return binaryFloat("__math_atan2", mathx.Atan2, args)
}
func builtinMathPow(args []bytecode.Value) (bytecode.Value, error) {
	return binaryFloat("__math_pow", mathx.Pow, args)
}
func builtinMathCopysign(args []bytecode.Value) (bytecode.Value, error) {
	return binaryFloat("__math_copysign", math.Copysign, args)
}
func builtinMathHypot(args []bytecode.Value) (bytecode.Value, error) {
	return binaryFloat("__math_hypot", mathx.Hypot, args)
}

// --- Integer math ------------------------------------------------------------

func builtinMathAbsInt(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_math_abs_Int: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_math_abs_Int: expected int")
	}
	v := args[0].Int
	if v < 0 {
		v = -v
	}
	return bytecode.NewInt(v), nil
}

func builtinModInt(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("_mod_Int: expected 2 args, got %d", len(args))
	}
	lhs, rhs := args[0], args[1]
	if lhs.Tag != rhs.Tag || (lhs.Tag != bytecode.TagInt && lhs.Tag != bytecode.TagFloat) {
		return bytecode.Value{}, fmt.Errorf("_mod_Int: expected ints")
	}
	return arith(bytecode.OpMod, lhs, rhs)
}

// --- Constants (take unit arg) -----------------------------------------------

func builtinMathPI(args []bytecode.Value) (bytecode.Value, error) {
	// PI() takes a unit argument
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_math_PI: expected 1 arg, got %d", len(args))
	}
	return bytecode.NewFloat(math.Pi), nil
}

func builtinMathE(args []bytecode.Value) (bytecode.Value, error) {
	// E() takes a unit argument
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_math_E: expected 1 arg, got %d", len(args))
	}
	return bytecode.NewFloat(math.E), nil
}

// --- Type conversion ---------------------------------------------------------

func builtinFloatToInt(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_floatToInt: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagFloat {
		return bytecode.Value{}, fmt.Errorf("_floatToInt: expected float")
	}
	return bytecode.NewInt(int64(args[0].Float())), nil
}

// __float_to_int is the numeric.go alias for floatToInt
func builtinFloatToInt2(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_float_to_int: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagFloat {
		return bytecode.Value{}, fmt.Errorf("_float_to_int: expected float")
	}
	return bytecode.NewInt(int64(args[0].Float())), nil
}

// __int_to_float is the numeric.go alias for intToFloat
func builtinIntToFloat2(args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("_int_to_float: expected 1 arg, got %d", len(args))
	}
	if args[0].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("_int_to_float: expected int")
	}
	return bytecode.NewFloat(float64(args[0].Int)), nil
}

// --- helpers -----------------------------------------------------------------

func unaryFloat(name string, fn func(float64) float64, args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("%s: expected 1 arg, got %d", name, len(args))
	}
	if args[0].Tag != bytecode.TagFloat {
		return bytecode.Value{}, fmt.Errorf("%s: expected float", name)
	}
	return bytecode.NewFloat(fn(args[0].Float())), nil
}

func unaryFloatBool(name string, fn func(float64) bool, args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 1 {
		return bytecode.Value{}, fmt.Errorf("%s: expected 1 arg, got %d", name, len(args))
	}
	if args[0].Tag != bytecode.TagFloat {
		return bytecode.Value{}, fmt.Errorf("%s: expected float", name)
	}
	return bytecode.NewBool(fn(args[0].Float())), nil
}

func binaryFloat(name string, fn func(float64, float64) float64, args []bytecode.Value) (bytecode.Value, error) {
	if len(args) != 2 {
		return bytecode.Value{}, fmt.Errorf("%s: expected 2 args, got %d", name, len(args))
	}
	if args[0].Tag != bytecode.TagFloat || args[1].Tag != bytecode.TagFloat {
		return bytecode.Value{}, fmt.Errorf("%s: expected floats", name)
	}
	return bytecode.NewFloat(fn(args[0].Float(), args[1].Float())), nil
}
