package kernel

import (
	"context"
	"math"
	"strings"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/mathx"
)

// intrinsic lists the library functions written in place. They are not compiled
// from their AILANG source, which is polymorphic.
var intrinsic = map[string]bool{
	"std/array.get": true, "std/array.length": true, "std/array.fromList": true, "std/array.toList": true,
	"std/array.make": true, "std/array.set": true, "std/array.updateMany": true,
	"std/array.sum": true, "std/array.dot": true, "std/array.argmax": true,
	"std/array.scale": true, "std/array.add": true, "std/array.sub": true, "std/array.mul": true,
	"std/array.axpy": true, "std/array.matvec": true, "std/array.matmul": true,
	"std/list.length": true, "std/list.range": true, "std/list.map": true, "std/list.zip": true,
	"std/list.foldl": true, "std/list.mapAccumL": true, "std/list.zipWith": true,
	"std/list.reverse": true, "std/list.take": true, "std/list.drop": true, "std/list.filter": true, "std/list.partition": true,
	"std/list.any": true, "std/list.all": true, "std/list.flatMap": true, "std/list.concat": true,
	"std/list.headOr": true, "std/list.lastOr": true, "std/list.nthOr": true,
	"std/list.head": true, "std/list.last": true, "std/list.nth": true, "std/array.getOpt": true,
	"std/list.sortBy": true, "std/list.contains": true,
	"std/option.getOrElse": true, "std/option.isSome": true, "std/option.isNone": true,
}

// builtinNames gives the library function a builtin is the body of.
var builtinNames = map[string]string{
	"_array_get": "std/array.get", "_array_length": "std/array.length",
	"_array_from_list": "std/array.fromList", "_array_to_list": "std/array.toList",
	"_array_make": "std/array.make", "_array_set": "std/array.set", "_array_update_many": "std/array.updateMany",
	"__array_f_sum": "std/array.sum", "__array_f_dot": "std/array.dot", "__array_f_argmax": "std/array.argmax",
	"__array_f_scale": "std/array.scale", "__array_f_add": "std/array.add", "__array_f_sub": "std/array.sub",
	"__array_f_mul": "std/array.mul", "__array_f_axpy": "std/array.axpy",
	"__array_f_matvec": "std/array.matvec", "__array_f_matmul": "std/array.matmul",
	"_len": "std/list.length", "_list_length": "std/list.length", "_list_range": "std/list.range",
	"_list_map": "std/list.map", "_list_zip": "std/list.zip", "_list_foldl": "std/list.foldl",
	"_list_mapAccumL": "std/list.mapAccumL",
	"_list_reverse":   "std/list.reverse", "_list_take": "std/list.take", "_list_drop": "std/list.drop",
	"_list_filter": "std/list.filter", "_list_any": "std/list.any", "_list_flatMap": "std/list.flatMap",
	"_list_sortBy": "std/list.sortBy", "_list_contains": "std/list.contains",
	"_concat_List":  "std/list.concat",
	"_math_abs_Int": "std/math.absInt", "_math_abs_Float": "std/math.absFloat", "_math_sqrt": "std/math.sqrt",
	"_math_floor": "std/math.floor", "_math_ceil": "std/math.ceil", "_math_round": "std/math.round",
	"_int_to_float": "std/math.intToFloat", "_float_to_int": "std/math.floatToInt",
	"_math_isInf": "std/math.isInf", "_math_isFinite": "std/math.isFinite",
	"_math_copysign": "std/math.copysign", "_math_lgamma": "std/math.lgamma",
	"_math_erf": "std/math.erf", "_math_erfc": "std/math.erfc",
	"_math_log2": "std/math.log2", "_math_cbrt": "std/math.cbrt",
	"_math_hypot": "std/math.hypot",
}

var bitwise = map[string]stmt.BinOpKind{
	"bitwiseAnd_Int": stmt.OpBitAnd, "bitwiseOr_Int": stmt.OpBitOr, "bitwiseXor_Int": stmt.OpBitXor,
	"shiftLeft_Int": stmt.OpShl, "shiftRight_Int": stmt.OpShr, "shiftRightLogical_Int": stmt.OpUshr,
}

// operator gives the operator that a builtin like _gt_Float is, which a match
// guard has in place of the operator.
func operator(name string) (stmt.BinOpKind, bool) {
	if op, ok := bitwise[name]; ok {
		return op, true
	}
	op, typ, _ := strings.Cut(strings.TrimPrefix(name, "_"), "_")
	if name == "_eq_String" || name == "_ne_String" {
		typ = "Int" // binop looks at the type itself
	}
	if name[0] != '_' || typ != "Int" && typ != "Float" && typ != "Bool" || typ == "Float" && op == "mod" {
		return 0, false
	}
	k, ok := map[string]stmt.BinOpKind{
		"add": stmt.OpAdd, "sub": stmt.OpSub, "mul": stmt.OpMul, "div": stmt.OpDiv, "mod": stmt.OpMod,
		"eq": stmt.OpEq, "ne": stmt.OpNeq, "lt": stmt.OpLt, "gt": stmt.OpGt, "le": stmt.OpLte, "ge": stmt.OpGte,
	}[op]
	return k, ok
}

// hostFunc is a Go function that compiled code may call. This list is all that
// compiled code can reach outside its own memory.
type hostFunc struct {
	name            string
	params, results []byte
	call            func(ctx context.Context, stack []uint64)
}

// hostFuncs holds the maths whose last bit depends on the implementation, so
// that the result is the VM's.
var hostFuncs = append([]hostFunc{
	{"poll", nil, []byte{i32}, func(ctx context.Context, stack []uint64) {
		stack[0] = 0
		if ctx.Err() != nil {
			stack[0] = 1
		}
	}},
	// What Go makes of a float outside int64 depends on the CPU, and so does the VM.
	{"toInt", []byte{f64}, []byte{i64}, func(_ context.Context, stack []uint64) {
		stack[0] = uint64(int64(math.Float64frombits(stack[0])))
	}},
	{"sameString", []byte{i64, i64}, []byte{i32}, nil},      // Module.sameString
	{"findString", []byte{i32, i32, i64}, []byte{i32}, nil}, // Module.findString
}, append(preds(mathPreds), maths(mathFuncs, mathFuncs2)...)...)

// mathFuncs are the functions the VM calls: internal/mathx, not math, whose
// results depend on the processor. Functions ported into mathWasm leave this
// table so they are no longer imported from the host module.
var mathFuncs = map[string]func(float64) float64{
	"round": math.Round, "log": mathx.Log, "log10": mathx.Log10, "log2": mathx.Log2, "tanh": mathx.Tanh,
	"atan": mathx.Atan,
	"asin": mathx.Asin, "acos": mathx.Acos, "sinh": mathx.Sinh, "cosh": mathx.Cosh, "asinh": mathx.Asinh,
	"acosh": mathx.Acosh, "atanh": mathx.Atanh, "expm1": mathx.Expm1, "log1p": mathx.Log1p,
	"lgamma": mathx.Lgamma, "erf": mathx.Erf, "erfc": mathx.Erfc, "cbrt": mathx.Cbrt,
}

var mathFuncs2 = map[string]func(a, b float64) float64{
	"pow": mathx.Pow, "atan2": mathx.Atan2, "hypot": mathx.Hypot, "copysign": math.Copysign,
}

var mathPreds = map[string]func(float64) bool{
	"isInf":    func(x float64) bool { return math.IsInf(x, 0) },
	"isFinite": func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) },
}

func preds(one map[string]func(float64) bool) []hostFunc {
	var out []hostFunc
	for _, n := range sortedKeys(one) {
		f := one[n]
		out = append(out, hostFunc{n, []byte{f64}, []byte{i32}, func(_ context.Context, stack []uint64) {
			x := math.Float64frombits(stack[0])
			stack[0] = 0
			if f(x) {
				stack[0] = 1
			}
		}})
	}
	return out
}

func maths(one map[string]func(float64) float64, two map[string]func(a, b float64) float64) []hostFunc {
	var out []hostFunc
	for _, n := range sortedKeys(one) {
		f := one[n]
		out = append(out, hostFunc{n, []byte{f64}, []byte{f64}, func(_ context.Context, stack []uint64) {
			stack[0] = math.Float64bits(f(math.Float64frombits(stack[0])))
		}})
	}
	for _, n := range sortedKeys(two) {
		f := two[n]
		out = append(out, hostFunc{n, []byte{f64, f64}, []byte{f64}, func(_ context.Context, stack []uint64) {
			stack[0] = math.Float64bits(f(math.Float64frombits(stack[0]), math.Float64frombits(stack[1])))
		}})
	}
	return out
}

// inPlace holds the maths that is one instruction and exact.
var inPlace = map[string]struct {
	from, to *typ
	op       byte
}{
	"sqrt": {tFloat, tFloat, 0x9f}, "floor": {tFloat, tFloat, 0x9c}, "ceil": {tFloat, tFloat, 0x9b},
	"absFloat": {tFloat, tFloat, 0x99}, "intToFloat": {tInt, tFloat, 0xb9},
}

// isMaths reports whether name is a std/math function known here. None fails.
func isMaths(name string) bool {
	n, ok := strings.CutPrefix(name, "std/math.")
	if !ok {
		return false
	}
	if _, ok := inPlace[n]; ok {
		return true
	}
	if _, ok := mathWasm[n]; ok {
		return true
	}
	switch n {
	case "PI", "E", "absInt", "floatToInt":
		return true
	case "poll", "toInt", "sameString", "findString":
		return false
	}
	for _, h := range hostFuncs {
		if h.name == n {
			return true
		}
	}
	return false
}

// library writes a call of a library function, or returns nil for another one.
func (c *gen) library(name string, args []stmt.Expr, hint *typ) *typ {
	if q := c.listForm(name, args); q != nil {
		return c.build(q, kList)
	}
	if want, ok := map[string]int{
		"std/array.get": 2, "std/array.length": 1, "std/list.length": 1, "std/array.fromList": 1,
		"std/array.make": 2, "std/array.set": 3, "std/array.updateMany": 2,
		"std/array.toList": 1, "std/array.sum": 1, "std/array.dot": 2, "std/array.argmax": 1,
		"std/array.scale": 2, "std/array.add": 2, "std/array.sub": 2, "std/array.mul": 2,
		"std/array.axpy": 3, "std/array.matvec": 4, "std/array.matmul": 5,
		"std/list.foldl": 3, "std/list.mapAccumL": 3,
		"std/list.reverse": 1, "std/list.take": 2, "std/list.drop": 2, "std/list.filter": 2, "std/list.partition": 2, "std/list.any": 2,
		"std/list.all": 2, "std/list.flatMap": 2, "std/list.concat": 2, "std/list.headOr": 2, "std/list.lastOr": 2,
		"std/list.nthOr": 3, "std/list.head": 1, "std/list.last": 1, "std/list.nth": 2, "std/array.getOpt": 2,
		"std/list.sortBy": 2, "std/list.contains": 2,
		"std/option.getOrElse": 2, "std/option.isSome": 1, "std/option.isNone": 1,
	}[name]; ok && len(args) != want {
		refuse("%s with %d arguments", name, len(args))
	}
	switch name {
	case "std/array.get":
		return c.index(c.sequence(args[0]), args[1])
	case "std/array.length", "std/list.length":
		c.get(c.sequence(args[0]).i + 1)
		c.op(opI64ExtendU)
		return tInt
	case "std/array.fromList":
		return c.build(c.seq(args[0]), kArray)
	case "std/array.toList":
		return c.build(c.seq(args[0]), kList)
	case "std/array.make":
		return c.arrayMake(args[0], args[1], hint)
	case "std/array.set":
		return c.arraySet(args[0], args[1], args[2])
	case "std/array.updateMany":
		return c.arrayUpdateMany(args[0], args[1])
	case "std/array.sum":
		return c.arrayFloatSum(args[0])
	case "std/array.dot":
		return c.arrayFloatDot(args[0], args[1])
	case "std/array.argmax":
		return c.arrayFloatArgmax(args[0])
	case "std/array.scale":
		return c.arrayFloatScale(args[0], args[1])
	case "std/array.add":
		return c.arrayFloatBinary(args[0], args[1], opF64Add)
	case "std/array.sub":
		return c.arrayFloatBinary(args[0], args[1], opF64Sub)
	case "std/array.mul":
		return c.arrayFloatBinary(args[0], args[1], opF64Mul)
	case "std/array.axpy":
		return c.arrayFloatAxpy(args[0], args[1], args[2])
	case "std/array.matvec":
		return c.arrayFloatMatvec(args[0], args[1], args[2], args[3])
	case "std/array.matmul":
		return c.arrayFloatMatmul(args[0], args[1], args[2], args[3], args[4])
	case "std/list.foldl":
		return c.fold(args[0], args[1], args[2], hint)
	case "std/list.mapAccumL":
		return c.mapAccum(args[0], args[1], args[2])
	case "std/list.take", "std/list.drop":
		return c.slice(args[0], args[1], name == "std/list.drop")
	case "std/list.filter":
		return c.filter(args[0], args[1])
	case "std/list.partition":
		return c.partition(args[0], args[1])
	case "std/list.any", "std/list.all":
		return c.some(args[0], args[1], name == "std/list.all")
	case "std/list.sortBy":
		return c.sortBy(args[0], args[1])
	case "std/list.contains":
		return c.contains(args[0], args[1])
	case "std/list.flatMap":
		return c.flatMap(args[0], args[1])
	case "std/list.concat":
		return c.concat(args[0], args[1], hint)
	case "std/list.headOr":
		return c.pick(args[0], func(local) { c.i64c(0) }, args[1])
	case "std/list.lastOr":
		return c.pick(args[0], c.lastIndex, args[1])
	case "std/list.nthOr":
		return c.pick(args[0], func(local) { c.want(args[1], tInt) }, args[2])
	case "std/list.head":
		return c.elemOpt(args[0], func(local) { c.i64c(0) })
	case "std/list.last":
		return c.elemOpt(args[0], c.lastIndex)
	case "std/list.nth", "std/array.getOpt":
		return c.elemOpt(args[0], func(local) { c.want(args[1], tInt) })
	case "std/option.isSome", "std/option.isNone":
		c.isTag(c.option(args[0]), strings.TrimPrefix(name, "std/option.is"))
		return tBool
	case "std/option.getOrElse":
		o := c.option(args[0])
		c.want(args[1], o.t.elem())
		out := c.kept(o.t.elem())
		some := c.isTag(o, "Some")
		c.open(opIf, blockVoid)
		c.load(o.part(some, 0))
		c.store(out)
		c.end()
		c.load(out)
		return out.t
	}
	if isMaths(name) {
		return c.maths(strings.TrimPrefix(name, "std/math."), args)
	}
	return nil
}

func (c *gen) builtin(name string, args []stmt.Expr, hint *typ) *typ {
	if name == "_list_tail" && len(args) == 2 {
		return c.tail(args[0], args[1])
	}
	if name == "_list_get" && len(args) == 2 { // only patterns have it, after a test of the length
		l := c.sequence(args[0])
		if l.t.elem() == tUnknown {
			panic(absent{})
		}
		return c.index(l, args[1])
	}
	if name == "_not_Bool" && len(args) == 1 {
		return c.unop(stmt.UnOp{Op: stmt.OpNot, Operand: args[0]})
	}
	if name == "_neg_Int" || name == "_neg_Float" {
		return c.unop(stmt.UnOp{Op: stmt.OpNeg, Operand: args[0]})
	}
	if op, ok := operator(name); ok && len(args) == 2 {
		return c.binop(op, args[0], args[1])
	}
	if lib := builtinNames[name]; lib != "" {
		if t := c.library(lib, args, hint); t != nil {
			return t
		}
	}
	refuse("calls %s", name)
	return nil
}

func (c *gen) maths(name string, args []stmt.Expr) *typ {
	if name == "PI" || name == "E" {
		c.f64c(map[string]float64{"PI": math.Pi, "E": math.E}[name])
		return tFloat
	}
	if m, ok := mathWasm[name]; ok {
		if len(args) != len(m.params) {
			refuse("std/math.%s with %d arguments", name, len(args))
		}
		for _, arg := range args {
			c.want(arg, tFloat)
		}
		c.mathCall(name, m)
		if len(m.results) == 1 && m.results[0] == i32 {
			return tBool
		}
		return tFloat
	}
	if mathFuncs2[name] != nil && len(args) == 2 {
		c.want(args[0], tFloat)
		c.want(args[1], tFloat)
		c.host(name)
		return tFloat
	}
	if len(args) != 1 || mathFuncs2[name] != nil {
		refuse("std/math.%s with %d arguments", name, len(args))
	}
	if o, ok := inPlace[name]; ok {
		c.want(args[0], o.from)
		c.op(o.op)
		return o.to
	}
	switch name {
	case "absInt":
		c.want(args[0], tInt)
		x := c.kept(tInt)
		c.i64c(0)
		c.get(x.i)
		c.op(opI64Sub)
		c.get(x.i)
		c.get(x.i)
		c.i64c(0)
		c.op(opI64LtS, opSelect)
		return tInt
	case "floatToInt":
		c.want(args[0], tFloat)
		x := c.kept(tFloat)
		c.get(x.i)
		c.f64c(-(1 << 63))
		c.op(opF64Ge)
		c.get(x.i)
		c.f64c(1 << 63)
		c.op(opF64Lt, 0x71) // i32.and; both are false for NaN
		c.open(opIf, i64)
		c.get(x.i)
		c.op(0xb0, opElse) // i64.trunc_f64_s
		c.get(x.i)
		c.host("toInt")
		c.end()
		return tInt
	}
	if mathPreds[name] != nil {
		c.want(args[0], tFloat)
		c.host(name)
		return tBool
	}
	c.want(args[0], tFloat)
	c.host(name)
	return tFloat
}
