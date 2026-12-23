package types

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// OperatorMethod returns the method name for an operator.
// Exported for use by the elaborator during dictionary-passing transformation.
// Binary operators map to their corresponding type class methods.
// Unary minus is handled as "neg" (negate) method in the Num class.
func OperatorMethod(op string, isUnary bool) string {
	// Handle unary operators
	if isUnary {
		switch op {
		case "-":
			return "neg" // Unary minus uses Num.neg method
		case "!":
			return "not" // Boolean not (if we have a Bool class)
		default:
			return ""
		}
	}

	// Binary operators
	switch op {
	case "+":
		return "add"
	case "-":
		return "sub"
	case "*":
		return "mul"
	case "/":
		return "div"
	case "==":
		return "eq"
	case "!=":
		return "neq"
	case "<":
		return "lt"
	case "<=":
		return "lte"
	case ">":
		return "gt"
	case ">=":
		return "gte"
	default:
		return ""
	}
}

// inferBinOp infers type of binary operation
func (tc *CoreTypeChecker) inferBinOp(ctx *InferenceContext, binop *core.BinOp) (*typedast.TypedBinOp, *TypeEnv, error) {
	// Infer operand types
	leftNode, _, err := tc.inferCore(ctx, binop.Left)
	if err != nil {
		return nil, ctx.env, err
	}

	rightNode, _, err := tc.inferCore(ctx, binop.Right)
	if err != nil {
		return nil, ctx.env, err
	}

	// Determine result type based on operator
	var resultType Type

	switch binop.Op {
	case "+", "-", "*", "/", "%":
		// Arithmetic operators - unify operand types first
		ctx.addConstraint(TypeEq{
			Left:  getType(leftNode),
			Right: getType(rightNode),
			Path:  []string{"arithmetic at " + binop.Span().String()},
		})

		// The result type is the same as the operand types
		resultType = getType(leftNode)

		// M-FIX-FLOAT-OP: Check BOTH operands for Fractional constraint
		// The Fractional constraint may be on either operand (e.g., PI() / 4.0)
		// where 4.0 has Fractional but PI() result type variable doesn't yet
		leftCls := tc.mostSpecificNumericClass(ctx, getType(leftNode))
		rightCls := tc.mostSpecificNumericClass(ctx, getType(rightNode))

		// Use the most specific class from either operand
		var cls string
		if leftCls == "Fractional" || rightCls == "Fractional" {
			cls = "Fractional"
		} else {
			cls = "Num"
		}

		// Attach ONE class constraint to the unified type
		ctx.addConstraint(ClassConstraint{
			Class:  cls, // "Fractional" or "Num"
			Type:   resultType,
			Path:   []string{binop.Span().String()},
			NodeID: binop.ID(), // keep this for operator→method linking
		})

	case "++":
		// M-CONCAT-DISAMBIG Phase 2 (v0.13.0): `++` is for lists only.
		// Strings build via `"${expr}"` interpolation, `concat([parts])`, or
		// `join(sep, parts)`. Mixing string and `++` gets a helpful error.
		leftType := getType(leftNode)
		rightType := getType(rightNode)

		if isStringTypeHead(leftType) || isStringTypeHead(rightType) {
			return nil, ctx.env, fmt.Errorf(
				"++ operator at %s: `++` is for lists only. "+
					"For strings use \"${expr}\" interpolation, concat([parts]), or join(sep, parts).",
				binop.Span())
		}

		elemType := ctx.freshTypeVar()
		ctx.addConstraint(TypeEq{
			Left:  leftType,
			Right: &TList{Element: elemType},
			Path:  []string{"list concat left at " + binop.Span().String()},
		})
		ctx.addConstraint(TypeEq{
			Left:  rightType,
			Right: &TList{Element: elemType},
			Path:  []string{"list concat right at " + binop.Span().String()},
		})
		resultType = &TList{Element: elemType}

	case "<", ">", "<=", ">=":
		// Comparison operators - require Ord constraint
		ctx.addConstraint(ClassConstraint{
			Class:  "Ord",
			Type:   getType(leftNode),
			Path:   []string{binop.Span().String()},
			NodeID: binop.ID(),
		})
		ctx.addConstraint(ClassConstraint{
			Class:  "Ord",
			Type:   getType(rightNode),
			Path:   []string{binop.Span().String()},
			NodeID: binop.ID(),
		})
		ctx.addConstraint(TypeEq{
			Left:  getType(leftNode),
			Right: getType(rightNode),
			Path:  []string{"comparison at " + binop.Span().String()},
		})
		resultType = TBool

	case "==", "!=":
		// Equality - require Eq constraint
		ctx.addConstraint(ClassConstraint{
			Class:  "Eq",
			Type:   getType(leftNode),
			Path:   []string{binop.Span().String()},
			NodeID: binop.ID(),
		})
		ctx.addConstraint(ClassConstraint{
			Class:  "Eq",
			Type:   getType(rightNode),
			Path:   []string{binop.Span().String()},
			NodeID: binop.ID(),
		})
		ctx.addConstraint(TypeEq{
			Left:  getType(leftNode),
			Right: getType(rightNode),
			Path:  []string{"equality at " + binop.Span().String()},
		})
		resultType = TBool

	case "&&", "||":
		// Boolean operators
		ctx.addConstraint(TypeEq{
			Left:  getType(leftNode),
			Right: TBool,
			Path:  []string{"boolean op at " + binop.Span().String()},
		})
		ctx.addConstraint(TypeEq{
			Left:  getType(rightNode),
			Right: TBool,
			Path:  []string{"boolean op at " + binop.Span().String()},
		})
		resultType = TBool

	case "&", "^", "<<", ">>":
		// Bitwise operators — int only
		ctx.addConstraint(TypeEq{
			Left:  getType(leftNode),
			Right: TInt,
			Path:  []string{"bitwise op at " + binop.Span().String()},
		})
		ctx.addConstraint(TypeEq{
			Left:  getType(rightNode),
			Right: TInt,
			Path:  []string{"bitwise op at " + binop.Span().String()},
		})
		resultType = TInt

	default:
		return nil, ctx.env, fmt.Errorf("unknown binary operator: %s", binop.Op)
	}

	// Combine effects
	effects := ctx.unionEffects(getEffectRow(leftNode), getEffectRow(rightNode))

	return &typedast.TypedBinOp{
		TypedExpr: typedast.TypedExpr{
			NodeID:    binop.ID(),
			Span:      binop.Span(),
			Type:      resultType,
			EffectRow: effects,
			Core:      binop,
		},
		Op:    binop.Op,
		Left:  leftNode,
		Right: rightNode,
	}, ctx.env, nil
}

// inferUnOp infers type of unary operation
func (tc *CoreTypeChecker) inferUnOp(ctx *InferenceContext, unop *core.UnOp) (*typedast.TypedUnOp, *TypeEnv, error) {
	// Infer operand type
	operandNode, _, err := tc.inferCore(ctx, unop.Operand)
	if err != nil {
		return nil, ctx.env, err
	}

	var resultType Type

	switch unop.Op {
	case "-":
		// Negation - requires Num constraint
		ctx.addConstraint(ClassConstraint{
			Class:  "Num",
			Type:   getType(operandNode),
			Path:   []string{unop.Span().String()},
			NodeID: unop.ID(),
		})
		resultType = getType(operandNode)

	case "not":
		// Boolean negation
		ctx.addConstraint(TypeEq{
			Left:  getType(operandNode),
			Right: TBool,
			Path:  []string{"not at " + unop.Span().String()},
		})
		resultType = TBool

	case "~":
		// Bitwise NOT — int only
		ctx.addConstraint(TypeEq{
			Left:  getType(operandNode),
			Right: TInt,
			Path:  []string{"bitwise not at " + unop.Span().String()},
		})
		resultType = TInt

	default:
		return nil, ctx.env, fmt.Errorf("unknown unary operator: %s", unop.Op)
	}

	return &typedast.TypedUnOp{
		TypedExpr: typedast.TypedExpr{
			NodeID:    unop.ID(),
			Span:      unop.Span(),
			Type:      resultType,
			EffectRow: getEffectRow(operandNode),
			Core:      unop,
		},
		Op:      unop.Op,
		Operand: operandNode,
	}, ctx.env, nil
}

func (ctx *InferenceContext) recordFloatEqPeer(peer Type) {
	switch tv := peer.(type) {
	case *TVar:
		if ctx.floatEqTVar == nil {
			ctx.floatEqTVar = make(map[string]bool)
		}
		ctx.floatEqTVar[tv.Name] = true
	case *TVar2:
		if ctx.floatEqTVar2 == nil {
			ctx.floatEqTVar2 = make(map[string]bool)
		}
		ctx.floatEqTVar2[tv.Name] = true
	}
}

func (ctx *InferenceContext) syncNumericClassIndex() {
	if len(ctx.constraints) < ctx.numericScanIdx {
		ctx.numericScanIdx = 0
		ctx.floatEqTVar = nil
		ctx.floatEqTVar2 = nil
	}
	for ; ctx.numericScanIdx < len(ctx.constraints); ctx.numericScanIdx++ {
		if eq, ok := ctx.constraints[ctx.numericScanIdx].(TypeEq); ok {
			if isFloatType(eq.Left) {
				ctx.recordFloatEqPeer(eq.Right)
			}
			if isFloatType(eq.Right) {
				ctx.recordFloatEqPeer(eq.Left)
			}
		}
	}
	if len(ctx.qualifiedConstraints) < ctx.qualNumericScanIdx {
		ctx.qualNumericScanIdx = 0
		ctx.fractionalTVar = nil
		ctx.fractionalTVar2 = nil
		ctx.fractionalOther = ctx.fractionalOther[:0]
	}
	for ; ctx.qualNumericScanIdx < len(ctx.qualifiedConstraints); ctx.qualNumericScanIdx++ {
		cc := ctx.qualifiedConstraints[ctx.qualNumericScanIdx]
		if cc.Class != "Fractional" {
			continue
		}
		switch tv := cc.Type.(type) {
		case *TVar:
			if ctx.fractionalTVar == nil {
				ctx.fractionalTVar = make(map[string]bool)
			}
			ctx.fractionalTVar[tv.Name] = true
		case *TVar2:
			if ctx.fractionalTVar2 == nil {
				ctx.fractionalTVar2 = make(map[string]bool)
			}
			ctx.fractionalTVar2[tv.Name] = true
		default:
			if !isFloatType(cc.Type) {
				ctx.fractionalOther = append(ctx.fractionalOther, cc.Type)
			}
		}
	}
}

// mostSpecificNumericClass returns "Fractional" if any ClassConstraint on tUnified is Fractional,
// otherwise "Num". It ignores neutral classes (Eq/Ord/Show).
func (tc *CoreTypeChecker) mostSpecificNumericClass(ctx *InferenceContext, t Type) string {
	// M-FIX-FLOAT-OP: If type is already concrete float, use Fractional directly
	// This fixes operators on function results that return float (e.g., PI() / 4.0)
	if isFloatType(t) {
		return "Fractional"
	}

	ctx.syncNumericClassIndex()

	// M-FIX-FLOAT-OP: Check if type variable is equated with float via equality constraint
	// or carries a Fractional class constraint (#2903: O(1) incremental index).
	switch tv := t.(type) {
	case *TVar:
		if ctx.floatEqTVar[tv.Name] || ctx.fractionalTVar[tv.Name] {
			return "Fractional"
		}
		return "Num"
	case *TVar2:
		if ctx.floatEqTVar2[tv.Name] || ctx.fractionalTVar2[tv.Name] {
			return "Fractional"
		}
		return "Num"
	}

	for _, ct := range ctx.fractionalOther {
		if typesEqual(ct, t) {
			return "Fractional"
		}
	}
	return "Num"
}

// isFloatType checks if a type is float (either TFloat singleton or TCon float)
func isFloatType(t Type) bool {
	if t == TFloat {
		return true
	}
	if con, ok := t.(*TCon); ok && (con.Name == "float" || con.Name == "Float") {
		return true
	}
	return false
}

// isNeutralClass returns true for classes that don't influence numeric defaulting
func isNeutralClass(class string) bool {
	switch class {
	case "Eq", "Ord", "Show":
		return true
	default:
		return false
	}
}

// typesEqual compares types for equality (used for constraint matching)
func typesEqual(t1, t2 Type) bool {
	if t1 == nil || t2 == nil {
		return t1 == t2
	}

	switch typ1 := t1.(type) {
	case *TCon:
		if typ2, ok := t2.(*TCon); ok {
			return typ1.Name == typ2.Name
		}
	case *TVar:
		if typ2, ok := t2.(*TVar); ok {
			return typ1.Name == typ2.Name
		}
	case *TVar2:
		if typ2, ok := t2.(*TVar2); ok {
			return typ1.Name == typ2.Name
		}
	}

	// For more complex types, use string representation as fallback
	return t1.String() == t2.String()
}

// FillOperatorMethods fills in the Method field for resolved constraints
// by traversing the Core AST and matching NodeIDs (exported for REPL)
func (tc *CoreTypeChecker) FillOperatorMethods(expr core.CoreExpr) {
	// fmt.Printf("DEBUG FillOperatorMethods called with %T\n", expr)
	tc.walkCore(expr)
}

// walkCore recursively walks the Core AST to fill operator methods
func (tc *CoreTypeChecker) walkCore(expr core.CoreExpr) {
	if expr == nil {
		return
	}

	switch e := expr.(type) {
	case *core.BinOp:
		// If we have a resolved constraint for this node, fill in the method
		if rc, ok := tc.resolvedConstraints[e.ID()]; ok {
			method := OperatorMethod(e.Op, false)
			rc.Method = method
		}
		// Recurse on operands
		tc.walkCore(e.Left)
		tc.walkCore(e.Right)

	case *core.UnOp:
		// Fill in the method name for unary operators
		if rc, ok := tc.resolvedConstraints[e.ID()]; ok {
			rc.Method = OperatorMethod(e.Op, true)
		}
		tc.walkCore(e.Operand)

	case *core.Intrinsic:
		// Fill in the method name for intrinsic operators
		if rc, ok := tc.resolvedConstraints[e.ID()]; ok {
			// Map IntrinsicOp to operator string for OperatorMethod lookup
			opStr := intrinsicOpToString(e.Op)
			if opStr != "" {
				method := OperatorMethod(opStr, len(e.Args) == 1)
				rc.Method = method
				// DEBUG
				if tc.debugMode {
					fmt.Printf("[DEBUG] Intrinsic %s (node %d): class=%s, type=%s, method=%s\n",
						opStr, e.ID(), rc.ClassName, rc.Type, method)
				}
			}
		} else if tc.debugMode {
			fmt.Printf("[DEBUG] Intrinsic node %d has no resolved constraint\n", e.ID())
		}
		// Recurse on arguments
		for _, arg := range e.Args {
			tc.walkCore(arg)
		}

	case *core.Let:
		tc.walkCore(e.Value)
		tc.walkCore(e.Body)

	case *core.LetRec:
		for _, binding := range e.Bindings {
			tc.walkCore(binding.Value)
		}
		tc.walkCore(e.Body)

	case *core.Lambda:
		tc.walkCore(e.Body)

	case *core.App:
		tc.walkCore(e.Func)
		for _, arg := range e.Args {
			tc.walkCore(arg)
		}

	case *core.If:
		tc.walkCore(e.Cond)
		tc.walkCore(e.Then)
		tc.walkCore(e.Else)

	case *core.Match:
		tc.walkCore(e.Scrutinee)
		for _, arm := range e.Arms {
			tc.walkCore(arm.Body)
		}

	case *core.Record:
		for _, field := range e.Fields {
			tc.walkCore(field)
		}

	case *core.RecordAccess:
		tc.walkCore(e.Record)

	case *core.List:
		for _, elem := range e.Elements {
			tc.walkCore(elem)
		}

	// Atomic expressions don't need recursion
	case *core.Var, *core.Lit, *core.DictRef:
		return
	}
}

// intrinsicOpToString converts IntrinsicOp to operator string for method lookup
func intrinsicOpToString(op core.IntrinsicOp) string {
	switch op {
	case core.OpAdd:
		return "+"
	case core.OpSub:
		return "-"
	case core.OpMul:
		return "*"
	case core.OpDiv:
		return "/"
	case core.OpMod:
		return "%"
	case core.OpEq:
		return "=="
	case core.OpNe:
		return "!="
	case core.OpLt:
		return "<"
	case core.OpLe:
		return "<="
	case core.OpGt:
		return ">"
	case core.OpGe:
		return ">="
	case core.OpConcat:
		return "++"
	case core.OpAnd:
		return "&&"
	case core.OpOr:
		return "||"
	case core.OpNot:
		return "!"
	case core.OpNeg:
		return "-"
	default:
		return ""
	}
}

// isStringTypeHead reports whether t is the concrete `string` type.
// Used by the `++` operator to reject string operands (M-CONCAT-DISAMBIG Phase 2).
func isStringTypeHead(t Type) bool {
	if t == TString {
		return true
	}
	if con, ok := t.(*TCon); ok {
		return con.Name == "String" || con.Name == "string"
	}
	return false
}
