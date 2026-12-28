package smt

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/types"
)

// SMTContext holds the state needed for SMT-LIB generation.
type SMTContext struct {
	// Declarations accumulates SMT-LIB type declarations.
	Declarations []string
	// Variables maps AILANG parameter names to their SMT-LIB types.
	Variables map[string]string
	// DeclaredTypes tracks which ADT types have been declared.
	DeclaredTypes map[string]bool
	// ResolvedCallees tracks function names that have been resolved
	// as define-fun declarations for cross-function call support.
	ResolvedCallees map[string]bool
}

// NewSMTContext creates a new SMT encoding context.
func NewSMTContext() *SMTContext {
	return &SMTContext{
		Variables:       make(map[string]string),
		DeclaredTypes:   make(map[string]bool),
		ResolvedCallees: make(map[string]bool),
	}
}

// MapType maps an AILANG type to its SMT-LIB sort name.
// Returns the SMT-LIB sort string and an error if the type is not encodable.
func MapType(t types.Type) (string, error) {
	mode := currentIntEncoding()
	if mode == encodeBV64 && carriesInt(t, false) {
		return "", errBV64ScalarOnly
	}
	sort, err := mapType(t)
	if err != nil {
		return "", err
	}
	return mode.scalarSort(sort)
}

func mapType(t types.Type) (string, error) {
	if t == nil {
		return "", fmt.Errorf("nil type")
	}
	switch ty := t.(type) {
	case *types.TCon:
		return mapTCon(ty.Name)
	case *types.TVar:
		// Type variables are not directly encodable; they should be
		// monomorphized before SMT encoding.
		return "", fmt.Errorf("type variable %q cannot be encoded in SMT-LIB (needs monomorphization)", ty.Name)
	case *types.TFunc2:
		return "", fmt.Errorf("function types cannot be encoded in SMT-LIB")
	case *types.TList:
		elemSort, err := mapType(ty.Element)
		if err != nil {
			return "", fmt.Errorf("list element type: %w", err)
		}
		return fmt.Sprintf("(Seq %s)", elemSort), nil
	case *types.TRecord:
		return MapRecordSortName(ty), nil
	case *types.TTuple:
		elems := make([]string, len(ty.Elements))
		for i, el := range ty.Elements {
			sort, err := mapType(el)
			if err != nil {
				return "", fmt.Errorf("tuple component %d: %w", i, err)
			}
			elems[i] = sort
		}
		return tupleSortOf(elems)
	case *types.TApp:
		// TApp with a TCon constructor may be a parameterized ADT or list
		if con, ok := ty.Constructor.(*types.TCon); ok {
			if con.Name == "list" && len(ty.Args) == 1 {
				elemSort, err := mapType(ty.Args[0])
				if err != nil {
					return "", fmt.Errorf("list element type: %w", err)
				}
				return fmt.Sprintf("(Seq %s)", elemSort), nil
			}
			args := make([]string, len(ty.Args))
			for i, arg := range ty.Args {
				sort, err := mapType(arg)
				if err != nil {
					return "", err
				}
				args[i] = sort
			}
			if len(args) == 0 {
				return con.Name, nil
			}
			return "(" + con.Name + " " + strings.Join(args, " ") + ")", nil
		}
		return "", fmt.Errorf("parameterized type %v cannot be encoded in SMT-LIB", ty)
	default:
		return "", fmt.Errorf("unsupported type %T for SMT-LIB encoding", t)
	}
}

// mapTCon maps a type constructor name to SMT-LIB sort.
func mapTCon(name string) (string, error) {
	switch name {
	case "int":
		return "Int", nil
	case "float":
		return "Real", nil
	case "bool":
		return "Bool", nil
	case "string":
		return "String", nil
	case "unit", "()":
		return unitSortName, nil // the 0-tuple (tuple_sorts.go)
	default:
		// Assume it's an ADT name — return as-is for declare-datatype
		return name, nil
	}
}

// ADTVariant describes a single variant of an algebraic data type.
type ADTVariant struct {
	Name   string
	Fields []ADTField
}

// ADTField describes a field within an ADT variant.
type ADTField struct {
	Name string // Accessor name (auto-generated if not specified)
	Sort string // SMT-LIB sort name
}

// DeclareDatatype generates an SMT-LIB declare-datatype for an ADT.
// For enums (all variants have zero fields):
//
//	(declare-datatype Season ((LOW_SEASON) (HIGH_SEASON)))
//
// For ADTs with fields:
//
//	(declare-datatype Shape ((Circle (radius Int)) (Rect (width Int) (height Int))))
func DeclareDatatype(typeName string, variants []ADTVariant) string {
	var parts []string
	for _, v := range variants {
		if len(v.Fields) == 0 {
			parts = append(parts, fmt.Sprintf("(%s)", v.Name))
		} else {
			var fieldParts []string
			for _, f := range v.Fields {
				fieldParts = append(fieldParts, fmt.Sprintf("(%s %s)", f.Name, f.Sort))
			}
			parts = append(parts, fmt.Sprintf("(%s %s)", v.Name, strings.Join(fieldParts, " ")))
		}
	}
	return fmt.Sprintf("(declare-datatype %s (%s))", typeName, strings.Join(parts, " "))
}

// DeclareEnumDatatype is a convenience for enums (all nullary constructors).
func DeclareEnumDatatype(typeName string, variants []string) string {
	adtVariants := make([]ADTVariant, len(variants))
	for i, v := range variants {
		adtVariants[i] = ADTVariant{Name: v}
	}
	return DeclareDatatype(typeName, adtVariants)
}

// DeclareConst generates an SMT-LIB constant declaration.
//
//	(declare-const name sort)
func DeclareConst(name, sort string) string {
	return fmt.Sprintf("(declare-const %s %s)", name, sort)
}

// Assert generates an SMT-LIB assertion.
//
//	(assert expr)
func Assert(expr string) string {
	return fmt.Sprintf("(assert %s)", expr)
}

// AssertNot generates a negated SMT-LIB assertion.
//
//	(assert (not expr))
func AssertNot(expr string) string {
	return fmt.Sprintf("(assert (not %s))", expr)
}

// CheckSat returns the check-sat command.
func CheckSat() string {
	return "(check-sat)"
}

// GetModel returns the get-model command.
func GetModel() string {
	return "(get-model)"
}

// GetResultValue asks for the evaluated value of the result constant, so a
// counterexample reports a literal (S6): the model echoes `result` as its
// define-const body, a term over the inputs.
func GetResultValue() string {
	return "(get-value (result))"
}

// MapRecordSortName returns the SMT-LIB sort name for a record type.
// Named records use their TypeName directly; anonymous records get a
// deterministic name based on their fields (sorted alphabetically).
func MapRecordSortName(rec *types.TRecord) string {
	if rec.TypeName != "" {
		return rec.TypeName
	}
	// Anonymous record: build name from sorted field names, and from the
	// field sorts when two records share them (record_names.go).
	names := sortedFieldNames(rec.Fields)
	return disambiguatedRecordName("Record_"+strings.Join(names, "_"), rec)
}

// RecordConstructorName returns the SMT-LIB constructor name for a record.
//
//	(mk_Point ...) for record type Point
func RecordConstructorName(sortName string) string {
	return "mk_" + sortName
}

// smtReservedSymbols lists SMT-LIB 2.6 / Z3 reserved words and built-in head
// symbols that cannot be used unquoted as datatype field accessor names
// (e.g. `(lambda x)` is parsed by Z3 as a lambda binder).
var smtReservedSymbols = map[string]bool{
	"_": true, "!": true, "as": true, "let": true, "exists": true,
	"forall": true, "match": true, "par": true, "lambda": true,
	"true": true, "false": true, "not": true, "and": true, "or": true,
	"xor": true, "ite": true, "distinct": true, "div": true, "mod": true,
	"abs": true, "select": true, "store": true, "const": true,
	"assert": true, "check-sat": true, "get-model": true, "get-value": true,
	"declare-const": true, "declare-fun": true, "define-fun": true,
	"declare-datatype": true, "declare-datatypes": true,
	"set-logic": true, "set-option": true, "push": true, "pop": true,
	"reset": true, "exit": true,
}

// smtRecordAccessor returns a Z3-safe SMT-LIB symbol for a record field
// accessor. Reserved words and Z3 built-in head symbols (such as `lambda`,
// which Z3 parses as a binder even when pipe-quoted as `|lambda|`) are
// mangled with the `$fld_` prefix (no AILANG identifier can contain `$`),
// while ordinary field names are returned unchanged.
func smtRecordAccessor(name string) string {
	if smtReservedSymbols[name] {
		return "$fld_" + name
	}
	return name
}

// DeclareRecordDatatype generates an SMT-LIB declare-datatype for a record type.
// Records are modeled as single-constructor datatypes with named field accessors:
//
//	(declare-datatype Point ((mk_Point (x Int) (y Int))))
//
// Field order is alphabetical for deterministic output.
func DeclareRecordDatatype(sortName string, fields map[string]string) string {
	fieldNames := make([]string, 0, len(fields))
	for name := range fields {
		fieldNames = append(fieldNames, name)
	}
	sort.Strings(fieldNames)

	var adtFields []ADTField
	for _, name := range fieldNames {
		adtFields = append(adtFields, ADTField{Name: smtRecordAccessor(name), Sort: fields[name]})
	}

	ctor := ADTVariant{
		Name:   RecordConstructorName(sortName),
		Fields: adtFields,
	}
	return DeclareDatatype(sortName, []ADTVariant{ctor})
}

// MapRecordFields maps all fields of a record type to their SMT-LIB sorts.
// Returns the mapping and an error if any field type is not encodable.
func MapRecordFields(rec *types.TRecord) (map[string]string, error) {
	result := make(map[string]string, len(rec.Fields))
	for name, fieldType := range rec.Fields {
		sort, err := MapType(fieldType)
		if err != nil {
			return nil, fmt.Errorf("record field %q: %w", name, err)
		}
		result[name] = sort
	}
	return result, nil
}

// sortedFieldNames returns field names from a type map sorted alphabetically.
func sortedFieldNames(fields map[string]types.Type) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// SortedFieldNamesStr returns field names from a string map sorted alphabetically.
func SortedFieldNamesStr(fields map[string]string) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// BuiltinToSMTOp maps lowered AILANG builtin names to SMT-LIB operators.
// After op_lowering, operators become App(VarGlobal($builtin.XXX)) calls.
// This map reverses that transformation for SMT encoding.
var BuiltinToSMTOp = map[string]string{
	// Arithmetic
	"add_Int":   "+",
	"add_Float": "+",
	"sub_Int":   "-",
	"sub_Float": "-",
	"mul_Int":   "*",
	"mul_Float": "*",
	"div_Int":   smtIntDivTrunc,
	"div_Float": "/",
	"mod_Int":   smtIntModTrunc,
	"mod_Float": smtRealModTrunc,

	// Comparison
	"eq_Int":   "=",
	"eq_Float": "=",
	"eq_Bool":  "=",
	"ne_Int":   "distinct",
	"ne_Float": "distinct",
	"ne_Bool":  "distinct",
	"lt_Int":   "<",
	"lt_Float": "<",
	"le_Int":   "<=",
	"le_Float": "<=",
	"gt_Int":   ">",
	"gt_Float": ">",
	"ge_Int":   ">=",
	"ge_Float": ">=",

	// Boolean
	"and_Bool": "and",
	"or_Bool":  "or",
	"not_Bool": "not",

	// Unary
	"neg_Int":   "-",
	"neg_Float": "-",

	// String comparison (standard binary ops)
	"eq_String": "=",
	"_str_eq":   "=", // std/string's raw equality builtin (std/json's findInList): Go a == b
	"ne_String": "distinct",
	"lt_String": "str.<",
	"le_String": "str.<=",
}

// StringBuiltinSpecial maps AILANG string builtins that need non-standard encoding.
// These require special handling (operand flipping, extra args, etc.).
var StringBuiltinSpecial = map[string]StringBuiltinSpec{
	// gt_String(a,b) → (str.< b a) — flipped operands
	"gt_String": {Op: "str.<", FlipArgs: true},
	// ge_String(a,b) → (str.<= b a) — flipped operands
	"ge_String": {Op: "str.<=", FlipArgs: true},
	// concat_String(a,b) → (str.++ a b)
	"concat_String": {Op: "str.++"},
	// _str_len(s) → (str.len s) — unary
	"_str_len": {Op: "str.len", Unary: true},
	// _str_find(s,t) → (str.indexof s t 0) — append 0 as third arg
	"_str_find": {Op: "str.indexof", AppendZero: true},
	// _str_startsWith(s,p) → (str.prefixof p s) — flipped operands
	"_str_startsWith": {Op: "str.prefixof", FlipArgs: true},
	// _str_endsWith(s,x) → (str.suffixof x s) — flipped operands
	"_str_endsWith": {Op: "str.suffixof", FlipArgs: true},
	// _str_slice(s,start,end) → (str.substr s start' (- end start')), start' = max(start, 0): the runtime clamp (#2741)
	"_str_slice": {Op: "str.substr", SubstrMode: true},
	// _str_contains(s,sub) → (str.contains s sub)
	"_str_contains": {Op: "str.contains"},
	// _string_intToStr(n) → (ite (>= n 0) (str.from_int n) (str.++ "-" (str.from_int (- n))))
	//
	// M-SMT-INTERP-SHOW M2. Z3's str.from_int is defined only for non-negative
	// arguments and returns "" for a negative one, so the bare (str.from_int n)
	// would be SILENTLY WRONG for every negative input — AILANG renders -5 as
	// "-5" (strconv.Itoa). The sign branch makes the encoding exact, and it
	// never passes a negative to str.from_int, so it stays correct even if a
	// future solver starts defining that case.
	"_string_intToStr": {Op: "str.from_int", IntToStrMode: true},
}

// StringBuiltinSpec describes how to encode a string builtin in SMT-LIB.
type StringBuiltinSpec struct {
	Op         string // SMT-LIB operator name
	FlipArgs   bool   // Swap arg order (e.g., gt → lt with flipped args)
	Unary      bool   // Single argument
	AppendZero bool   // Append literal 0 as extra argument
	SubstrMode bool   // Convert (s, start, end) → (str.substr s start (- end start))
	// IntToStrMode encodes a signed integer→string conversion with an explicit
	// sign branch; see the "_string_intToStr" entry above.
	IntToStrMode bool
}

// ListBuiltinSpecial maps AILANG list builtins that need non-standard encoding.
var ListBuiltinSpecial = map[string]ListBuiltinSpec{
	// concat_List(xs, ys) → (seq.++ xs ys)
	"concat_List": {Op: "seq.++"},
	// :: (cons) → (seq.++ (seq.unit elem) list) — cons mode
	"::": {Op: "seq.++", ConsMode: true},
	// _list_length(xs) → (seq.len xs) — unary
	"_list_length": {Op: "seq.len", Unary: true},
	// _list_head(xs) → (seq.nth xs 0) — unary + append 0
	"_list_head": {Op: "seq.nth", Unary: true, AppendZero: true},
	// _list_nth(xs, i) → (seq.nth xs i) — binary
	"_list_nth": {Op: "seq.nth"},
	// _list_contains(xs, elem) → (seq.contains xs (seq.unit elem)) — contains mode
	"_list_contains": {Op: "seq.contains", ContainsMode: true},
	// _list_extract(xs, offset, length) → (seq.extract xs max(offset, 0) length) — ternary
	"_list_extract": {Op: "seq.extract", TernaryMode: true},
	// _list_tail(xs) → (seq.extract xs 1 (- (seq.len xs) 1)) — tail mode
	"_list_tail": {Op: "seq.extract", Unary: true, TailMode: true},
}

// ListBuiltinSpec describes how to encode a list builtin in SMT-LIB.
type ListBuiltinSpec struct {
	Op           string // SMT-LIB operator name
	Unary        bool   // Single argument
	AppendZero   bool   // Append literal 0 as extra argument
	ConsMode     bool   // First arg wrapped in (seq.unit ...)
	ContainsMode bool   // Second arg wrapped in (seq.unit ...) for element containment
	TernaryMode  bool   // Three arguments (e.g., seq.extract xs offset length)
	TailMode     bool   // _list_tail: (seq.extract xs 1 (- (seq.len xs) 1))
}

// RecursiveListBuiltins maps recursive list operation names to their descriptions.
// These are encoded via bounded unrolling (GenerateListUnrolling) rather than
// direct Z3 operator mapping.
var RecursiveListBuiltins = map[string]string{
	"_list_reverse": "reverse",
	"_list_take":    "take",
	"_list_drop":    "drop",
}

// NumericBuiltinSpecial maps AILANG numeric conversion builtins to SMT-LIB operators.
// intToFloat → Z3 to_real (exact conversion, no semantic gap).
// floatToInt → truncation toward zero, as the runtime does (Go int64(f)). Z3's
// to_int is FLOOR: encoding it directly proved floatToInt(-2.5) == -3, which is
// -2 at runtime.
var NumericBuiltinSpecial = map[string]NumericBuiltinSpec{
	"intToFloat":    {Op: "to_real", Unary: true},
	"_int_to_float": {Op: "to_real", Unary: true},
	"floatToInt":    {Op: smtTruncToInt, Unary: true},
	"_float_to_int": {Op: smtTruncToInt, Unary: true},
}

// smtTruncToInt is not an SMT-LIB operator: encodeNumericBuiltin expands it to
// truncation toward zero.
const smtTruncToInt = "$ail.trunc_to_int"

// NumericBuiltinSpec describes how to encode a numeric conversion builtin in SMT-LIB.
type NumericBuiltinSpec struct {
	Op    string // SMT-LIB operator name (to_real, to_int)
	Unary bool   // Always true for conversions
}

// StdlibStringToSMT maps std/string function names to their builtin equivalents.
// Only trivial wrappers (1:1 forwarding) with Z3 SMT-LIB equivalents are listed.
var StdlibStringToSMT = map[string]string{
	"length":     "_str_len",
	"substring":  "_str_slice",
	"find":       "_str_find",
	"startsWith": "_str_startsWith",
	"endsWith":   "_str_endsWith",
	"contains":   "_str_contains",
	// M-SMT-INTERP-SHOW M2: the normalizer emits the $builtin ref directly, but a
	// user's own `import std/string (intToStr)` should verify too.
	"intToStr": "_string_intToStr",
}

// StdlibListToSMT maps std/list function names to their builtin equivalents.
var StdlibListToSMT = map[string]string{
	"length":   "_list_length",
	"reverse":  "_list_reverse",
	"take":     "_list_take",
	"drop":     "_list_drop",
	"contains": "_list_contains",
	// concat = xs ++ ys: (seq.++ xs ys), sort-polymorphic. Before this every
	// caller was skipped (a generic callee signature), and the bare-name callee
	// lookup collided with std/bytes.concat.
	"concat": "concat_List",
	// Defaulted element access (listDefaultedAccess): sort-polymorphic in Z3's
	// sequence theory, so their generic signatures never need monomorphising.
	"nthOr":   listNthOr,
	"nth_or":  listNthOr,
	"headOr":  listHeadOr,
	"head_or": listHeadOr,
	"lastOr":  listLastOr,
	"last_or": listLastOr,
	// Option-returning accessors: their result sort is read from the call's
	// elaborated type (encodeOptionAccess).
	"head": listHeadOpt,
	"nth":  listNthOpt,
	"last": listLastOpt,
}

// StdlibOptionToSMT maps std/option functions with a direct encoding over the
// Option datatype (declare-datatype Option (par (a) ((Some (Some_0 a)) (None)))).
var StdlibOptionToSMT = map[string]string{
	"getOrElse": optGetOrElse,
	"isSome":    optIsSome,
	"isNone":    optIsNone,
}

// Encoder-internal names for std/list's defaulted accessors. They are not
// runtime builtins: only ResolveStdlibToBuiltin produces them.
const (
	listNthOr  = "$ail.list_nth_or"
	listHeadOr = "$ail.list_head_or"
	listLastOr = "$ail.list_last_or"

	listHeadOpt  = "$ail.list_head"
	listNthOpt   = "$ail.list_nth"
	listLastOpt  = "$ail.list_last"
	optGetOrElse = "$ail.option_get_or_else"
	optIsSome    = "$ail.option_is_some"
	optIsNone    = "$ail.option_is_none"
)

// ResolveStdlibToBuiltin checks if a module/function pair refers to a stdlib
// function with a known SMT mapping, and returns the equivalent builtin name.
func ResolveStdlibToBuiltin(module, name string) (string, bool) {
	switch module {
	case "std/string":
		if builtinName, ok := StdlibStringToSMT[name]; ok {
			return builtinName, true
		}
		if builtinName, ok := stdlibStringExtra[name]; ok {
			return builtinName, true
		}
	case "std/list":
		if builtinName, ok := StdlibListToSMT[name]; ok {
			return builtinName, true
		}
	case "std/option":
		if builtinName, ok := StdlibOptionToSMT[name]; ok {
			return builtinName, true
		}
	case "std/math":
		if builtinName, ok := StdlibMathToSMT[name]; ok {
			return builtinName, true
		}
	}
	return "", false
}
