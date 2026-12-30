package smt

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// substrStartVar is the let-bound, clamped start index of an encoded
// substring (see SubstrMode in encodeStringBuiltin).
const substrStartVar = "$ail_substr_start"

// encodeApp handles function application.
// After op_lowering, most operators appear as App(VarGlobal($builtin.XXX), args).
func encodeApp(app *core.App) (string, error) {
	// Direct unbounded sequence quantifier encoding for first-order all/any.
	if call, ok := matchHOFCall(app); ok && isDirectListQuantifier(call) {
		return encodeListQuantifier(call)
	}
	// Check for builtin operator pattern: App(VarGlobal($builtin.XXX), args)
	if vg, ok := app.Func.(*core.VarGlobal); ok && vg.Ref.Module == "$builtin" {
		if isBitwiseBuiltin(vg.Ref.Name) {
			return encodeBitwise(app, vg.Ref.Name, app.Args)
		}
		// Standard builtins (direct op mapping)
		smtOp, isBuiltin := BuiltinToSMTOp[vg.Ref.Name]
		if isBuiltin && intArithBuiltins[vg.Ref.Name] {
			return encodeIntArith(smtOp, app.Args)
		}
		if isBuiltin {
			if currentIntEncoding() == encodeBV64 && strings.HasSuffix(vg.Ref.Name, "_Int") {
				smtOp = bv64IntBuiltinOp(smtOp)
			}
			return encodeBuiltinOp(smtOp, app.Args)
		}
		// String builtins with special encoding
		if spec, ok := StringBuiltinSpecial[vg.Ref.Name]; ok {
			return encodeStringBuiltin(spec, app.Args)
		}
		// List builtins with special encoding
		if spec, ok := ListBuiltinSpecial[vg.Ref.Name]; ok {
			return encodeListBuiltin(spec, app.Args)
		}
		if enc, ok, err := encodeListDefaultedAccess(vg.Ref.Name, app.Args); ok {
			return enc, err
		}
		// Numeric conversion builtins (intToFloat → to_real, floatToInt → truncation)
		if spec, ok := NumericBuiltinSpecial[vg.Ref.Name]; ok {
			return encodeNumericBuiltin(spec, app.Args)
		}
		if enc, ok, err := encodeOpaqueBuiltin(vg.Ref.Name, app.Args); ok {
			return enc, err
		}
		if enc, ok, err := encodeFindIndexNode(vg.Ref.Name, app); ok {
			return enc, err
		}
	}

	// Check for stdlib function with SMT mapping (std/string, std/list wrappers)
	if vg, ok := app.Func.(*core.VarGlobal); ok {
		if builtinName, mapped := ResolveStdlibToBuiltin(vg.Ref.Module, vg.Ref.Name); mapped {
			if spec, ok := StringBuiltinSpecial[builtinName]; ok {
				return encodeStringBuiltin(spec, app.Args)
			}
			if spec, ok := ListBuiltinSpecial[builtinName]; ok {
				return encodeListBuiltin(spec, app.Args)
			}
			if enc, ok, err := encodeListDefaultedAccess(builtinName, app.Args); ok {
				return enc, err
			}
			if enc, ok, err := encodeOptionAccess(builtinName, app); ok {
				return enc, err
			}
			if enc, ok, err := encodeMathCall(builtinName, dropUnitArgs(app.Args)); ok {
				return enc, err
			}
			if enc, ok, err := encodeStringExtra(builtinName, app.Args); ok {
				return enc, err
			}
			if enc, ok, err := encodeListReverse(builtinName, app); ok {
				return enc, err
			}
		}
	}

	// Check for curried builtin: App(App(VarGlobal($builtin.XXX), [arg1]), [arg2])
	if innerApp, ok := app.Func.(*core.App); ok {
		if vg, ok := innerApp.Func.(*core.VarGlobal); ok && vg.Ref.Module == "$builtin" {
			// Combine args: inner args + outer args
			allArgs := make([]core.CoreExpr, 0, len(innerApp.Args)+len(app.Args))
			allArgs = append(allArgs, innerApp.Args...)
			allArgs = append(allArgs, app.Args...)

			if isBitwiseBuiltin(vg.Ref.Name) {
				return encodeBitwise(app, vg.Ref.Name, allArgs)
			}
			smtOp, isBuiltin := BuiltinToSMTOp[vg.Ref.Name]
			if isBuiltin && intArithBuiltins[vg.Ref.Name] {
				return encodeIntArith(smtOp, allArgs)
			}
			if isBuiltin {
				if currentIntEncoding() == encodeBV64 && strings.HasSuffix(vg.Ref.Name, "_Int") {
					smtOp = bv64IntBuiltinOp(smtOp)
				}
				return encodeBuiltinOp(smtOp, allArgs)
			}
			// String builtins with special encoding (curried)
			if spec, ok := StringBuiltinSpecial[vg.Ref.Name]; ok {
				return encodeStringBuiltin(spec, allArgs)
			}
			// List builtins with special encoding (curried)
			if spec, ok := ListBuiltinSpecial[vg.Ref.Name]; ok {
				return encodeListBuiltin(spec, allArgs)
			}
			// Numeric conversion builtins (curried)
			if spec, ok := NumericBuiltinSpecial[vg.Ref.Name]; ok {
				return encodeNumericBuiltin(spec, allArgs)
			}
		}
		// Curried stdlib call: App(App(VarGlobal(std/string.XXX), [arg1]), [arg2])
		if vg, ok := innerApp.Func.(*core.VarGlobal); ok {
			if builtinName, mapped := ResolveStdlibToBuiltin(vg.Ref.Module, vg.Ref.Name); mapped {
				allArgs := make([]core.CoreExpr, 0, len(innerApp.Args)+len(app.Args))
				allArgs = append(allArgs, innerApp.Args...)
				allArgs = append(allArgs, app.Args...)
				if spec, ok := StringBuiltinSpecial[builtinName]; ok {
					return encodeStringBuiltin(spec, allArgs)
				}
				if spec, ok := ListBuiltinSpecial[builtinName]; ok {
					return encodeListBuiltin(spec, allArgs)
				}
			}
		}
	}

	// Check for std/list builtins (:: and concat_List registered under std/list module)
	if vg, ok := app.Func.(*core.VarGlobal); ok && vg.Ref.Module == "std/list" {
		if spec, ok := ListBuiltinSpecial[vg.Ref.Name]; ok {
			return encodeListBuiltin(spec, app.Args)
		}
	}

	// Cross-function call: App(VarGlobal(module.funcName), args)
	// where (module, funcName) has been resolved as a define-fun or contract callee.
	if vg, ok := app.Func.(*core.VarGlobal); ok && vg.Ref.Module != "$builtin" {
		symKey := normalizeCallKey(vg.Ref.Module, vg.Ref.Name, activeRootModule, activeImportedModules).String()
		if activeResolvedCallees != nil && activeResolvedCallees[symKey] {
			return encodeResolvedApplication(symKey, app.Args)
		}
		// Contract-based callee: retain actual arguments and their finite facts.
		if activeContractCallees != nil {
			if _, ok := activeContractCallees[symKey]; ok {
				return encodeContractApplication(symKey, app.Args)
			}
		}
		// Leak guard: an unresolved call to a KNOWN user function (as opposed to an
		// ADT constructor) would emit a raw uninterpreted symbol and make Z3
		// hard-error with "unknown constant". Skip the whole function gracefully
		// instead. Covers record/enum-returning callees and user functions called
		// inside requires/ensures predicates. See M-SMT-CALLEE-SORT-GATE.
		if activeUserFunctions[symKey] {
			return "", unencodableUserCallError(symKey)
		}
		if vg.Ref.Module != "std/list" && vg.Ref.Module != "std/string" {
			// ADT constructor application
			name := stripConstructorPrefix(vg.Ref.Name)
			return encodeCheckedConstructor(app, name, app.Args)
		}
	}

	// Plain variable application — check if it's a resolved callee (current-module function call)
	if v, ok := app.Func.(*core.Var); ok {
		// A local variable hides a function of its name.
		if _, local := activeParamRenames[v.Name]; local {
			return "", fmt.Errorf("%w: call of the local function value %s", ErrUnsupportedConstruct, v.Name)
		}
		key, _ := currentCallKey(v)
		symKey := key.String()
		if activeResolvedCallees != nil && activeResolvedCallees[symKey] {
			return encodeResolvedApplication(symKey, app.Args)
		}
		if activeContractCallees != nil {
			if _, ok := activeContractCallees[symKey]; ok {
				return encodeContractApplication(symKey, app.Args)
			}
		}
		// Leak guard (see VarGlobal branch above): unresolved call to a known user
		// function → skip gracefully rather than leak a raw "unknown constant".
		if activeUserFunctions[symKey] {
			return "", unencodableUserCallError(symKey)
		}
		// Otherwise treat as constructor reference
		name := stripConstructorPrefix(v.Name)
		if len(app.Args) == 0 {
			return encodeCheckedConstructor(app, name, nil)
		}
		return encodeCheckedConstructor(app, name, app.Args)
	}

	// A call the encoder has no SMT form for is a capability boundary of the
	// fragment (#757): reported as a skip, never as a verifier error.
	if builtin, ok := app.Func.(*core.VarGlobal); ok && builtin.Ref.Module == "$builtin" {
		return "", unsupportedBuiltinApplication{builtin.Ref.Name, app}
	}
	return "", fmt.Errorf("%w: unsupported application: %s", ErrUnsupportedConstruct, app.String())
}

// encodeBuiltinOp encodes a builtin operator application.
func encodeBuiltinOp(smtOp string, args []core.CoreExpr) (string, error) {
	if len(args) == 1 {
		// Unary: (- x) or (not x)
		arg, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(%s %s)", smtOp, arg), nil
	}
	if len(args) == 2 {
		// Binary: (>= x 0), (= a b)
		hint := ""
		if smtOp == "=" || smtOp == "distinct" {
			if hint = namedSortOfExpr(args[0]); hint == "" {
				hint = namedSortOfExpr(args[1])
			}
		}
		left, err := encodeExprWithSortHint(args[0], hint)
		if err != nil {
			return "", err
		}
		right, err := encodeExprWithSortHint(args[1], hint)
		if err != nil {
			return "", err
		}
		if smtOp == "bvsdiv" || smtOp == "bvsrem" {
			return encodeBV64Division(smtOp, left, right)
		}
		return applyBinaryOp(smtOp, left, right), nil
	}
	return "", fmt.Errorf("builtin %q with unexpected arity %d", smtOp, len(args))
}

// encodeStringBuiltin encodes a string builtin with special handling.
func encodeStringBuiltin(spec StringBuiltinSpec, args []core.CoreExpr) (string, error) {
	if spec.Unary {
		if len(args) != 1 {
			return "", fmt.Errorf("string builtin %q expects 1 arg, got %d", spec.Op, len(args))
		}
		arg, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		result := fmt.Sprintf("(%s %s)", spec.Op, arg)
		if spec.Op == "str.len" {
			result = smtIntToAILANGInt(result)
		}
		return result, nil
	}

	// IntToStrMode: intToStr(n) → (ite (>= n 0) (str.from_int n) (str.++ "-" (str.from_int (- n))))
	//
	// Z3's str.from_int returns "" for a negative argument, so the sign must be
	// handled explicitly or every negative input would be proved to render as
	// the empty string. See StringBuiltinSpecial["_string_intToStr"].
	if spec.IntToStrMode {
		if len(args) != 1 {
			return "", fmt.Errorf("string builtin %q expects 1 arg, got %d", spec.Op, len(args))
		}
		n, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		n = ailangIntToSMTInt(n)
		return fmt.Sprintf("(ite (>= %s 0) (%s %s) (str.++ \"-\" (%s (- %s))))",
			n, spec.Op, n, spec.Op, n), nil
	}

	// SubstrMode: _str_slice(s, start, end) →
	//   (let (($ail_substr_start (ite (< start 0) 0 start)))
	//     (str.substr s $ail_substr_start (- end $ail_substr_start)))
	//
	// The runtime clamps all indices (start<0→0, end<0→0, end>len→len,
	// start>end→""). str.substr already agrees on every case but one: for a
	// negative offset it returns "", where the runtime starts at 0. Encoding
	// start unclamped proved `substring(s, -1, 1) == ""` for a call that returns
	// s's first character (#2741). Clamping start alone is exact: Z3 proves this
	// term equal to the runtime's clamp for every s, start and end (see
	// TestSubstrEncodingMatchesRuntimeClamp).
	//
	// A literal start is folded instead: a non-negative one needs no clamp and
	// a negative one is 0. The ite costs Z3's string solver a case split, and on
	// a find/substring chain that turned a 1s proof into a timeout; a literal
	// start (`substring(s, 0, n)`) is the common case and is exact unclamped.
	if spec.SubstrMode {
		if len(args) != 3 {
			return "", fmt.Errorf("string builtin %q expects 3 args, got %d", spec.Op, len(args))
		}
		s, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		start, err := EncodeExpr(args[1])
		if err != nil {
			return "", err
		}
		end, err := EncodeExpr(args[2])
		if err != nil {
			return "", err
		}
		if lit, ok := args[1].(*core.Lit); ok && lit.Kind == core.IntLit {
			if v, ok := lit.Value.(int64); ok {
				st := ailangIntToSMTInt(start)
				if v < 0 {
					st = "0"
				}
				return fmt.Sprintf("(%s %s %s (- %s %s))", spec.Op, s, st, ailangIntToSMTInt(end), st), nil
			}
		}
		return fmt.Sprintf("(let ((%s (ite (< %s 0) 0 %s))) (%s %s %s (- %s %s)))",
			substrStartVar, ailangIntToSMTInt(start), ailangIntToSMTInt(start),
			spec.Op, s, substrStartVar, ailangIntToSMTInt(end), substrStartVar), nil
	}

	if len(args) < 2 {
		return "", fmt.Errorf("string builtin %q expects at least 2 args, got %d", spec.Op, len(args))
	}

	left, err := EncodeExpr(args[0])
	if err != nil {
		return "", err
	}
	right, err := EncodeExpr(args[1])
	if err != nil {
		return "", err
	}

	if spec.FlipArgs {
		left, right = right, left
	}

	if spec.AppendZero {
		return smtIntToAILANGInt(fmt.Sprintf("(%s %s %s 0)", spec.Op, left, right)), nil
	}

	return fmt.Sprintf("(%s %s %s)", spec.Op, left, right), nil
}

// encodeUserFunctionCall encodes a call to a user-defined function
// that has been resolved as a define-fun in the SMT-LIB context.
//
// A zero-arg AILANG function `f()` desugars to `f(_: ())` and is called with a
// single unit literal. Unit carries no information and the define-fun drops the
// unit parameter (see isUnitParam), so unit arguments are dropped here too. A call
// with no remaining arguments is a nullary define-fun, i.e. an SMT-LIB constant,
// and is referenced by its bare name (`(f)` is not a valid SMT-LIB term).
func encodeUserFunctionCall(funcName string, args []core.CoreExpr) (string, error) {
	encodedArgs := make([]string, 0, len(args))
	for i, arg := range args {
		if isUnitLiteral(arg) {
			continue
		}
		encoded, err := EncodeExpr(arg)
		if err != nil {
			return "", fmt.Errorf("function call %s arg %d: %w", funcName, i, err)
		}
		encodedArgs = append(encodedArgs, encoded)
	}
	addDefinitionObligations(funcName, encodedArgs)
	addLevelRequires(funcName, encodedArgs)
	if len(encodedArgs) == 0 {
		return functionSymbol(funcName), nil
	}
	return fmt.Sprintf("(%s %s)", functionSymbol(funcName), strings.Join(encodedArgs, " ")), nil
}

// isUnitLiteral reports whether a Core expression is the unit value `()`.
func isUnitLiteral(e core.CoreExpr) bool {
	lit, ok := e.(*core.Lit)
	return ok && lit.Kind == core.UnitLit
}

// encodeConstructorApp encodes an ADT constructor application.
func encodeConstructorApp(ctorName string, args []core.CoreExpr, fieldHints []string) (string, error) {
	if len(args) == 0 {
		return ctorName, nil
	}
	encodedArgs := make([]string, len(args))
	for i, arg := range args {
		if sort := constructorFieldSeqSort(ctorName, i); sort != "" && isEmptyListLiteral(arg) {
			encodedArgs[i] = fmt.Sprintf("(as seq.empty %s)", sort) // JArray([])
			continue
		}
		hint := ""
		if i < len(fieldHints) {
			hint = fieldHints[i]
		}
		encoded, err := encodeExprWithSortHint(arg, hint)
		if err != nil {
			return "", fmt.Errorf("constructor arg %d: %w", i, err)
		}
		encodedArgs[i] = encoded
	}
	addDefinitionObligations(ctorName, encodedArgs) // a call to an unrolled level
	addLevelRequires(ctorName, encodedArgs)
	return fmt.Sprintf("(%s %s)", ctorName, strings.Join(encodedArgs, " ")), nil
}

// encodeListBuiltin encodes a list builtin with special handling.
func encodeListBuiltin(spec ListBuiltinSpec, args []core.CoreExpr) (string, error) {
	if spec.ConsMode {
		// :: (cons): (seq.++ (seq.unit head) tail)
		if len(args) != 2 {
			return "", fmt.Errorf("cons (::) expects 2 args, got %d", len(args))
		}
		head, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		// `x :: []` IS the singleton sequence. Emitting it as such keeps Z3
		// inferring the element sort from the head, instead of appending an
		// empty literal whose sort has to be guessed (ailang#689).
		if isEmptyListLiteral(args[1]) {
			return fmt.Sprintf("(seq.unit %s)", head), nil
		}
		tail, err := EncodeExpr(args[1])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(seq.++ (seq.unit %s) %s)", head, tail), nil
	}

	if spec.ContainsMode {
		// _list_contains(xs, elem) → (seq.contains xs (seq.unit elem))
		// Z3's seq.contains checks for subsequence, so we wrap elem in seq.unit
		if len(args) != 2 {
			return "", fmt.Errorf("list builtin %q expects 2 args, got %d", spec.Op, len(args))
		}
		xs, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		elem, err := EncodeExpr(args[1])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(%s %s (seq.unit %s))", spec.Op, xs, elem), nil
	}

	if spec.TernaryMode {
		// _list_extract(xs, offset, length) → (seq.extract xs max(offset, 0) length)
		if len(args) != 3 {
			return "", fmt.Errorf("list builtin %q expects 3 args, got %d", spec.Op, len(args))
		}
		a, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		b, err := EncodeExpr(args[1])
		if err != nil {
			return "", err
		}
		c, err := EncodeExpr(args[2])
		if err != nil {
			return "", err
		}
		// The runtime starts at 0 for a negative offset, where seq.extract
		// returns the empty sequence (as #2741 for substring).
		offset := ailangIntToSMTInt(b)
		if strings.Trim(offset, "0123456789") != "" {
			offset = fmt.Sprintf("(ite (< %[1]s 0) 0 %[1]s)", offset)
		}
		return fmt.Sprintf("(%s %s %s %s)", spec.Op, a, offset, ailangIntToSMTInt(c)), nil
	}

	if spec.TailMode {
		// _list_tail(xs) → (seq.extract xs 1 (- (seq.len xs) 1))
		if len(args) != 1 {
			return "", fmt.Errorf("list builtin %q expects 1 arg, got %d", spec.Op, len(args))
		}
		arg, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(seq.extract %s 1 (- (seq.len %s) 1))", arg, arg), nil
	}

	if spec.Unary {
		if len(args) != 1 {
			return "", fmt.Errorf("list builtin %q expects 1 arg, got %d", spec.Op, len(args))
		}
		arg, err := EncodeExpr(args[0])
		if err != nil {
			return "", err
		}
		if spec.AppendZero {
			// _list_head: (seq.nth xs 0)
			return fmt.Sprintf("(%s %s 0)", spec.Op, arg), nil
		}
		result := fmt.Sprintf("(%s %s)", spec.Op, arg)
		if spec.Op == "seq.len" {
			result = smtIntToAILANGInt(result)
		}
		return result, nil
	}

	// Binary: concat_List(xs, ys) → (seq.++ xs ys), _list_nth(xs, i) → (seq.nth xs i)
	if len(args) < 2 {
		return "", fmt.Errorf("list builtin %q expects at least 2 args, got %d", spec.Op, len(args))
	}

	// seq.++ takes two sequences of one sort: an empty-list operand (typed
	// [α], which would default to (Seq Int)) takes the other operand's sort.
	hint := ""
	if spec.Op == "seq.++" {
		if hint = seqSortOf(args[0]); hint == "" {
			hint = seqSortOf(args[1])
		}
	}
	left, err := encodeExprWithSortHint(args[0], hint)
	if err != nil {
		return "", err
	}
	right, err := encodeExprWithSortHint(args[1], hint)
	if err != nil {
		return "", err
	}

	if spec.Op == "seq.nth" {
		right = ailangIntToSMTInt(right)
	}
	return fmt.Sprintf("(%s %s %s)", spec.Op, left, right), nil
}

// encodeNumericBuiltin encodes numeric conversion builtins (intToFloat → to_real,
// floatToInt → truncation toward zero).
func encodeNumericBuiltin(spec NumericBuiltinSpec, args []core.CoreExpr) (string, error) {
	if len(args) != 1 {
		return "", fmt.Errorf("numeric builtin %q expects 1 arg, got %d", spec.Op, len(args))
	}
	arg, err := EncodeExpr(args[0])
	if err != nil {
		return "", err
	}
	if spec.Op == smtTruncToInt {
		if currentIntEncoding() == encodeBV64 {
			return "", bv64ModeUnsupported("floatToInt")
		}
		return fmt.Sprintf("(ite (>= %[1]s 0.0) (to_int %[1]s) (- (to_int (- %[1]s))))", arg), nil
	}
	return fmt.Sprintf("(%s %s)", spec.Op, ailangIntToSMTInt(arg)), nil
}

// encodeListDefaultedAccess encodes std/list's defaulted element accessors with
// the runtime's semantics (std/list.ail nthOr/headOr/lastOr):
//
//	nthOr(xs, i, d)  = if 0 <= i < len(xs) then xs[i] else d
//	headOr(xs, d)    = if len(xs) == 0 then d else xs[0]
//	lastOr(xs, d)    = if len(xs) == 0 then d else xs[len(xs)-1]
//	take(n, xs)      = the first max(n, 0) elements    (_list_take)
//	drop(n, xs)      = xs without its first n elements; xs itself when n <= 0
//
// take/drop were listed as encodable (RecursiveListBuiltins) but only a
// never-called unrolling generator existed, so every caller failed to encode.
// seq.extract is exact: a negative length gives the empty sequence and an
// over-long one stops at the end, as the runtime's take does.
// ok is false when name is not one of them.
func encodeListDefaultedAccess(name string, args []core.CoreExpr) (string, bool, error) {
	want := map[string]int{listNthOr: 3, listHeadOr: 2, listLastOr: 2, "_list_take": 2, "_list_drop": 2}[name]
	if want == 0 {
		return "", false, nil
	}
	if len(args) != want {
		return "", true, fmt.Errorf("%w: %s expects %d args, got %d", ErrUnsupportedConstruct, name, want, len(args))
	}
	enc := make([]string, len(args))
	for i, a := range args {
		e, err := EncodeExpr(a)
		if err != nil {
			return "", true, err
		}
		enc[i] = e
	}
	switch name {
	case "_list_take":
		return fmt.Sprintf("(seq.extract %[2]s 0 %[1]s)", ailangIntToSMTInt(enc[0]), enc[1]), true, nil
	case "_list_drop":
		return fmt.Sprintf("(ite (<= %[1]s 0) %[2]s (seq.extract %[2]s %[1]s (- (seq.len %[2]s) %[1]s)))", ailangIntToSMTInt(enc[0]), enc[1]), true, nil
	}
	xs := enc[0]
	switch name {
	case listNthOr:
		i, d := ailangIntToSMTInt(enc[1]), enc[2]
		return fmt.Sprintf("(ite (and (>= %[2]s 0) (< %[2]s (seq.len %[1]s))) (seq.nth %[1]s %[2]s) %[3]s)", xs, i, d), true, nil
	case listHeadOr:
		return fmt.Sprintf("(ite (= (seq.len %[1]s) 0) %[2]s (seq.nth %[1]s 0))", xs, enc[1]), true, nil
	default: // listLastOr
		return fmt.Sprintf("(ite (= (seq.len %[1]s) 0) %[2]s (seq.nth %[1]s (- (seq.len %[1]s) 1)))", xs, enc[1]), true, nil
	}
}
