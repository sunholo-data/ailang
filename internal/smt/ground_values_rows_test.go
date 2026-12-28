package smt_test

import "strings"

// groundRow is one operation over parameters a, b, c, checked on every
// combination of its inputs.
type groundRow struct {
	op     string
	params []string
	result string
	in     [][]string

	// covers names encoder entries the operation reaches without spelling them.
	covers []string
	// undecided is the number of cases the verifier neither proves nor refutes:
	// the operation is encoded by facts, not exactly. More is a loss of precision.
	undecided int
	// overflow and rounding are the numbers of cases that differ because the
	// model's int is unbounded or its float is a real number. Both are disclosed.
	overflow, rounding int
	// partial marks an operation whose encoding gives a value where the runtime
	// stops with an error. Proofs are partial-correctness, so this is sound, but
	// a new one must be noticed.
	partial bool
}

func row(op, params, result string, in ...[]string) groundRow {
	return groundRow{op: op, params: strings.Fields(params), result: result, in: in}
}

func (r groundRow) undecidedAtMost(n int) groundRow   { r.undecided = n; return r }
func (r groundRow) overflows(n int) groundRow         { r.overflow = n; return r }
func (r groundRow) rounds(n int) groundRow            { r.rounding = n; return r }
func (r groundRow) provesPastErrors() groundRow       { r.partial = true; return r }
func (r groundRow) covering(keys ...string) groundRow { r.covers = keys; return r }

const minInt = "0x8000000000000000" // the decimal form does not parse

var (
	gInt   = []string{"0", "1", "-1", "-7", "9"}
	gDiv   = []string{"0", "1", "-1", "3", "-3"}
	gBig   = []string{"0", "1", "-1", "9223372036854775807", minInt}
	gFew   = []string{"-1", "0", "2"}
	gShift = []string{"0", "1", "63", "64", "-1"}
	gFloat = []string{"0.0", "1.0", "-2.5", "0.5", "2.5"}
	gFewF  = []string{"-1.5", "0.0", "2.0"}
	gBool  = []string{"true", "false"}
	gStr   = []string{`""`, `"a"`, `"abcab"`, `"éa"`, `"😀x"`, `"q\"\\\n"`}
	gSub   = []string{`""`, `"a"`, `"ab"`, `"é"`, `"\\"`}
	gFewS  = []string{`"a"`, `"b\\"`, `"é"`}
	gIdx   = []string{"-1", "0", "1", "2", "9"}
	gList  = []string{"[]", "[1]", "[1, 2, 3]", "[2, 2]"}
	gOpt   = []string{"None", "Some(-3)"}
)

var hofSpec = []string{"list:_list_length", "list:_list_head", "list:_list_tail"}

var groundRows = append([]groundRow{
	row("a + b", "int int", "int", gInt, gInt),
	row("a - b", "int int", "int", gInt, gInt),
	row("a * b", "int int", "int", gInt, gInt),
	row("a / b", "int int", "int", gInt, gDiv),
	row("a % b", "int int", "int", gInt, gDiv).provesPastErrors(),
	row("a + b", "int int", "int", gBig, gBig).overflows(6),
	row("a - b", "int int", "int", gBig, gBig).overflows(6),
	row("a * b", "int int", "int", gBig, gBig).overflows(6),
	row("a / b", "int int", "int", gBig, gBig).overflows(1),
	row("a % b", "int int", "int", gBig, gBig).provesPastErrors(),
	row("-a", "int", "int", gBig).overflows(1),
	row("a == b", "int int", "bool", gInt, gDiv),
	row("a != b", "int int", "bool", gInt, gDiv),
	row("a < b", "int int", "bool", gBig, gBig),
	row("a <= b", "int int", "bool", gBig, gBig),
	row("a > b", "int int", "bool", gBig, gBig),
	row("a >= b", "int int", "bool", gBig, gBig),

	row("a + b", "float float", "float", gFloat, gFloat),
	row("a - b", "float float", "float", gFloat, gFloat),
	row("a * b", "float float", "float", gFloat, gFloat),
	row("a / b", "float float", "float", gFloat, gFloat),
	row("a % b", "float float", "float", gFloat, gFloat),
	row("a + b", "float float", "float", []string{"0.1"}, []string{"0.2"}).rounds(1),
	row("-a", "float", "float", gFloat),
	row("a == b", "float float", "bool", gFewF, gFloat),
	row("a != b", "float float", "bool", gFewF, gFloat),
	row("a < b", "float float", "bool", gFewF, gFloat),
	row("a <= b", "float float", "bool", gFewF, gFloat),
	row("a > b", "float float", "bool", gFewF, gFloat),
	row("a >= b", "float float", "bool", gFewF, gFloat),

	row("a && b", "bool bool", "bool", gBool, gBool),
	row("a || b", "bool bool", "bool", gBool, gBool),
	row("(!a)", "bool", "bool", gBool),
	row("a == b", "bool bool", "bool", gBool, gBool),
	row("a != b", "bool bool", "bool", gBool, gBool),

	row("a & b", "int int", "int", gBig, gBig),
	row("a ^ b", "int int", "int", gBig, gBig),
	row("bitwiseOr_Int(a, b)", "int int", "int", gBig, gBig),
	row("~a", "int", "int", gBig),
	row("a << b", "int int", "int", gBig, gShift),
	row("a >> b", "int int", "int", gBig, gShift),
	row("shiftRightLogical_Int(a, b)", "int int", "int", gBig, gShift),
	row("bitwiseOr(a, b)", "int int", "int", gFew, gFew).undecidedAtMost(9),
	row("shiftRightLogical(a, b)", "int int", "int", gFew, gShift).undecidedAtMost(12),

	row("a == b", "string string", "bool", gStr, gFewS),
	row("a != b", "string string", "bool", gStr, gFewS),
	row("a < b", "string string", "bool", gStr, gFewS),
	row("a <= b", "string string", "bool", gStr, gFewS),
	row("a > b", "string string", "bool", gStr, gFewS),
	row("a >= b", "string string", "bool", gStr, gFewS),
	row(`"${a}|${show(b)}"`, "string int", "string", gStr, gFew),
	row("intToStr(a)", "int", "string", gBig).covering("string:_string_intToStr"),
	row("S.length(a)", "string", "int", gStr).covering("string:_str_len"),
	row("substring(a, b, c)", "string int int", "string", []string{`""`, `"abc"`, `"😀éx"`}, gIdx, gIdx).covering("string:_str_slice"),
	row("S.find(a, b)", "string string", "int", gStr, gSub).covering("string:_str_find"),
	row("S.contains(a, b)", "string string", "bool", gStr, gSub).covering("string:_str_contains"),
	row("startsWith(a, b)", "string string", "bool", gStr, gSub).covering("string:_str_startsWith"),
	row("endsWith(a, b)", "string string", "bool", gStr, gSub).covering("string:_str_endsWith"),
	row("charAt(a, b)", "string int", "string", []string{`""`, `"😀éx"`}, gIdx).provesPastErrors(),
	row("charCode(a)", "string", "int", []string{`"a"`, `"é"`, `"😀"`, `""`, `"ab"`}).undecidedAtMost(3),
	row("trim(a)", "string", "string", append([]string{`" é\n"`}, gStr...)).undecidedAtMost(6),
	row("toUpper(a)", "string", "string", gStr).undecidedAtMost(2),
	row("toLower(a)", "string", "string", append([]string{`"ÉA"`}, gStr...)).undecidedAtMost(3),
	row("replace(a, b, c)", "string string string", "string", gStr, gSub, []string{`""`, `"a"`}).undecidedAtMost(15),
	row("repeat(a, b)", "string int", "string", gStr, []string{"-1", "0", "1", "3"}).undecidedAtMost(10),
	row("stringToInt(a)", "string", "Option[int]", []string{`""`, `"12"`, `"007"`, `"-7"`, `"+5"`, `" 3"`, `"a"`, `"é"`,
		`"9223372036854775807"`, `"9223372036854775808"`}).undecidedAtMost(3),
	row("split(a, b)", "string string", "[string]", gStr, gSub).undecidedAtMost(11),
	row("chars(a)", "string", "[string]", gStr).undecidedAtMost(5),
	row("join(a, b)", "string [string]", "string", gSub, []string{"[]", `["é"]`, `["a", "b"]`}).undecidedAtMost(5),

	row("L.length(a)", "[int]", "int", gList).covering("list:_list_length"),
	row("a ++ b", "[int] [int]", "[int]", gList, gList).covering("list:concat_List"),
	row("L.concat(a, b)", "[int] [int]", "[int]", gList, gList),
	row("a :: b", "int [int]", "[int]", gFew, gList).covering("list:::"),
	row("reverse(a)", "[int]", "[int]", gList).undecidedAtMost(1),
	row("take(b, a)", "[int] int", "[int]", gList, gIdx),
	row("drop(b, a)", "[int] int", "[int]", gList, gIdx),
	row("L.contains(a, b)", "[int] int", "bool", gList, gFew).covering("list:_list_contains"),
	row("nthOr(a, b, -99)", "[int] int", "int", gList, gIdx),
	row("headOr(a, -99)", "[int]", "int", gList),
	row("lastOr(a, -99)", "[int]", "int", gList),
	row("nth(a, b)", "[int] int", "Option[int]", gList, gIdx),
	row("head(a)", "[int]", "Option[int]", gList),
	row("last(a)", "[int]", "Option[int]", gList),
	row(`L.map(\x. x * 2, a)`, "[int]", "[int]", gList).covering(hofSpec...),
	row(`L.filter(\x. x > 1, a)`, "[int]", "[int]", gList),
	row(`foldl(\acc x. acc * 2 - x, 1, a)`, "[int]", "int", gList).undecidedAtMost(1),
	row(`any(\x. x > 1, a)`, "[int]", "bool", gList),
	row(`all(\x. x > 1, a)`, "[int]", "bool", gList),
	row(`L.flatMap(\x. [x, 0 - x], a)`, "[int]", "[int]", gList).undecidedAtMost(1),
	row(`findIndex(\x. x > 1, a)`, "[int]", "Option[int]", gList),
	row("getOrElse(a, b)", "Option[int] int", "int", gOpt, gFew),
	row("isSome(a)", "Option[int]", "bool", gOpt),
	row("isNone(a)", "Option[int]", "bool", gOpt),

	row("M.floatToInt(a)", "float", "int", gFloat).covering("numeric:_float_to_int"),
	row("M.intToFloat(a)", "int", "float", gBig).covering("numeric:_int_to_float").rounds(2),
	row("floor(a)", "float", "float", gFloat),
	row("ceil(a)", "float", "float", gFloat),
	row("round(a)", "float", "float", gFloat),
	row("absFloat(a)", "float", "float", gFloat),
	row("absInt(a)", "int", "int", gBig).overflows(1),
	row("sqrt(a)", "float", "float", gFloat).undecidedAtMost(3),
	row("exp(a)", "float", "float", gFloat).undecidedAtMost(4),
	row("log(a)", "float", "float", gFloat).undecidedAtMost(2),
	row("sin(a)", "float", "float", gFloat).undecidedAtMost(5),
	row("cos(a)", "float", "float", gFloat).undecidedAtMost(5),
	row("pow(a, b)", "float float", "float", gFloat, gFloat).undecidedAtMost(11),
	row("PI() + a", "float", "float", []string{"0.0"}).rounds(1),
	row("E() + a", "float", "float", []string{"0.0"}).rounds(1),

	row("encode(js(a))", "string", "string", gStr).covering("opaque:_json_encode").undecidedAtMost(6),
	row("match decode(a) { Ok(_) => true, Err(_) => false }", "string", "bool",
		[]string{`""`, `"1"`, `"{"`}).covering("opaque:_json_decode").undecidedAtMost(3),
	row("sha256Hex(a)", "string", "string", gFewS).covering("opaque:_crypto_sha256hex").undecidedAtMost(3),
	row("escapeXml(a)", "string", "string", append([]string{`"<&>'"`}, gStr...)).covering("opaque:_escapeXml").undecidedAtMost(2),
}, directBuiltinRows()...)

// directBuiltinRows calls builtins by their own names. Operators normally reach
// the encoder as type-class methods, which bypass these entries.
func directBuiltinRows() []groundRow {
	inputs := map[string][]string{"int": gFew, "float": gFewF, "bool": gBool, "string": gFewS}
	types := map[string]string{"Int": "int", "Float": "float", "Bool": "bool", "String": "string"}
	var out []groundRow
	for op, sorts := range map[string]string{
		"add": "Int Float", "sub": "Int Float", "mul": "Int Float", "div": "Int Float", "mod": "Int Float",
		"eq": "Int Float Bool String", "ne": "Int Float Bool String",
		"lt": "Int Float String", "le": "Int Float String", "gt": "Int Float String", "ge": "Int Float String",
		"and": "Bool", "or": "Bool", "concat": "String",
	} {
		for _, sort := range strings.Fields(sorts) {
			typ := types[sort]
			result := typ
			if strings.Contains(" eq ne lt le gt ge ", " "+op+" ") {
				result = "bool"
			}
			r := row(op+"_"+sort+"(a, b)", typ+" "+typ, result, inputs[typ], inputs[typ])
			r.partial = op == "mod" && sort == "Int"
			if op == "div" && sort == "Float" {
				r = r.rounds(1) // 2.0 / -1.5
			}
			out = append(out, r)
		}
	}
	return append(out,
		row("not_Bool(a)", "bool", "bool", gBool),
		row("neg_Int(a)", "int", "int", gFew),
		row("neg_Float(a)", "float", "float", gFewF),
		row("_str_eq(a, b)", "string string", "bool", gStr, gSub),
		row("bitwiseAnd_Int(a, b)", "int int", "int", gFew, gFew),
		row("bitwiseXor_Int(a, b)", "int int", "int", gFew, gFew),
		row("bitwiseNot_Int(a)", "int", "int", gFew),
		row("shiftLeft_Int(a, b)", "int int", "int", gFew, gShift),
		row("shiftRight_Int(a, b)", "int int", "int", gFew, gShift),
		row("floatToInt(a)", "float", "int", gFloat),
		row("intToFloat(a)", "int", "float", gFew),
		row("_list_head(a)", "[int]", "int", gList),
		row("_list_nth(a, b)", "[int] int", "int", gList, gIdx),
		row("_list_extract(a, b, c)", "[int] int int", "[int]", []string{"[]", "[1, 2, 3]"}, gIdx, gIdx),
		row("_list_reverse(a)", "[int]", "[int]", gList).undecidedAtMost(4), // encoded only as std/list.reverse
		row("_list_take(b, a)", "[int] int", "[int]", gList, gIdx),
		row("_list_drop(b, a)", "[int] int", "[int]", gList, gIdx),
		row(`_list_any(\x. x > 1, a)`, "[int]", "bool", gList),
	)
}

// uncoveredOperations are the encoder entries with no row, and why.
var uncoveredOperations = map[string]string{
	"hof:map_List":       "no source form reaches this name",
	"hof:filter_List":    "no source form reaches this name",
	"hof:foldl_List":     "no source form reaches this name",
	"std/list:head_or":   "renamed to headOr; the old name no longer imports",
	"std/list:last_or":   "renamed to lastOr; the old name no longer imports",
	"std/list:nth_or":    "renamed to nthOr; the old name no longer imports",
	"std/math:abs_Float": "renamed to absFloat; the old name no longer imports",
	"std/math:abs_Int":   "renamed to absInt; the old name no longer imports",
}
