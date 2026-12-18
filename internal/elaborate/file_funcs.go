package elaborate

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// funcToLambda converts function to lambda
func (e *Elaborator) funcToLambda(f *FuncSig) (lam core.CoreExpr, err error) {
	// #2273: the signature's type variables are in scope (and rigid) for the
	// body and the annotations below.
	sig := e.openSignature(f.FuncDecl)
	defer func() { e.closeSignature(sig, lam) }()
	// Parameters are in scope for the body (#1467).
	e.pushScope(f.Params...)
	body, err := e.elaborateExpr(f.Body)
	e.popScope()
	if err != nil {
		return nil, err
	}

	lambda := &core.Lambda{
		CoreNode: e.makeNodeFromFunc(f),
		Params:   f.Params,
		Body:     body,
	}

	if f.FuncDecl != nil {
		e.recordSignatureAnnots(lambda, f.FuncDecl.Params, f.FuncDecl.ReturnType, false)
	}

	// M-CAPABILITY-BUDGETS: Preserve effect annotations for the type checker
	// This ensures @limit=N budget annotations are preserved through elaboration
	if f.FuncDecl != nil && len(f.FuncDecl.Effects) > 0 {
		effectNames := ast.EffectNames(f.FuncDecl.Effects)
		e.effectAnnots[lambda.ID()] = effectNames
		e.effectAnnotsFull[lambda.ID()] = f.FuncDecl.Effects
	}

	return lambda, nil
}

// elaborateContracts elaborates contract properties to Core contracts.
// M-VERIFY: Contract expressions reference function parameters by name.
func (e *Elaborator) elaborateContracts(props []*ast.Property) ([]*core.Contract, error) {
	if len(props) == 0 {
		return nil, nil
	}

	var contracts []*core.Contract
	for _, prop := range props {
		// Only process requires/ensures contracts (skip forall properties)
		if prop.Kind != ast.RequiresKind && prop.Kind != ast.EnsuresKind && prop.Kind != ast.InvariantKind {
			continue
		}

		// Elaborate the predicate expression to Core
		coreExpr, err := e.elaborateExpr(prop.Expr)
		if err != nil {
			return nil, fmt.Errorf("elaborating contract: %w", err)
		}

		// Map AST kind to Core kind
		var kind core.ContractKind
		switch prop.Kind {
		case ast.RequiresKind:
			kind = core.RequiresKind
		case ast.EnsuresKind:
			kind = core.EnsuresKind
		case ast.InvariantKind:
			kind = core.InvariantKind
		}

		// Generate message from expression if not provided
		message := prop.Name
		if message == "" {
			message = prop.Expr.String()
		}

		// Format location
		location := fmt.Sprintf("%s:%d:%d", prop.Pos.File, prop.Pos.Line, prop.Pos.Column)

		contracts = append(contracts, &core.Contract{
			Kind:     kind,
			Expr:     coreExpr,
			Message:  message,
			Location: location,
		})
	}

	return contracts, nil
}

// elaborateNode handles any AST node
func (e *Elaborator) elaborateNode(node ast.Node) (core.CoreExpr, error) {
	switch n := node.(type) {
	case ast.Expr:
		return e.elaborateExpr(n)
	case *ast.FuncDecl:
		return e.elaborateFuncDecl(n)
	case *ast.TypeDecl:
		// Type declarations don't produce Core expressions
		// They register constructors for use in expressions
		return e.elaborateTypeDecl(n)
	default:
		return nil, fmt.Errorf("elaboration not implemented for %T", node)
	}
}

// elaborateTypeDecl processes a type declaration and registers its constructors
// Type declarations don't produce Core expressions - they have side effects:
// 1. Register constructors in the elaborator's constructor map
// 2. Add constructors to the module interface (for exports)
// 3. M-DX19: Track types with `deriving (Eq)` for automatic Eq instance generation
func (e *Elaborator) elaborateTypeDecl(decl *ast.TypeDecl) (core.CoreExpr, error) {
	// Extract type name
	typeName := decl.Name

	// A lowercase name in the body must be a parameter or a type (#2211).
	if err := e.checkTypeDeclVars(decl); err != nil {
		return nil, err
	}

	// M-AI-GO-TO-LANGUAGE: Validate deriving (Json) monomorphic constraints early
	if err := checkDerivingJsonPoly(nil, decl); err != nil {
		return nil, err
	}

	// M-DX19: Check for deriving (Eq) clause
	hasDerivingEq := hasDeriveKind(decl, ast.DeriveEq)

	// M-DX19: Validate deriving (Eq) constraints
	if hasDerivingEq {
		// Reject polymorphic types (require typeclass constraints which aren't supported yet)
		if len(decl.TypeParams) > 0 {
			return nil, fmt.Errorf("cannot derive Eq for polymorphic type %s[%s] without Eq constraints (deferred to v0.7+)",
				typeName, decl.TypeParams[0])
		}
		// Record this type as having derived Eq
		e.derivedEqTypes[typeName] = true
	}

	// Process the type definition
	switch def := decl.Definition.(type) {
	case *ast.AlgebraicType:
		// Process each constructor in the ADT
		// M-TAPP-FIX: Track type parameter count for proper TApp generation
		typeParamCount := len(decl.TypeParams)
		for _, ctor := range def.Constructors {
			// M-POLY-ADT: Convert AST field types to internal types
			// This is critical for correctly typing constructors like Err(string) in Result[a]
			var fieldTypes []types.Type
			for _, field := range ctor.Fields {
				if field.Type != nil {
					fieldTypes = append(fieldTypes, e.astTypeToInternalType(field.Type))
				} else {
					fieldTypes = append(fieldTypes, nil)
				}
			}
			if hasDerivingEq {
				for i, ft := range fieldTypes {
					e.recordDerivedEqField(typeName, fmt.Sprintf("field %d of constructor %s", i+1, ctor.Name), ft)
				}
			}
			// Register constructor with actual field types and type param names
			e.RegisterConstructorWithFields(typeName, ctor.Name, len(ctor.Fields), false, typeParamCount, decl.TypeParams, fieldTypes)
		}

		// M-STREAM-DX/M4: Register type alias for single-constructor ADTs wrapping a record
		// This enables `t.name` field access on newtype-pattern ADTs like `type Item = Item({name: string})`
		// The unifier's expandAlias will expand TCon("Item") -> TRecord{name: string} during unification,
		// allowing TRecordOpen (from field access) to unify with the expanded record type.
		// Only applies when: exactly 1 constructor, exactly 1 field, field is a record type.
		if len(def.Constructors) == 1 && len(decl.TypeParams) == 0 {
			ctor := def.Constructors[0]
			if len(ctor.Fields) == 1 && ctor.Fields[0].Type != nil {
				if _, isRecord := ctor.Fields[0].Type.(*ast.RecordType); isRecord {
					recordType := e.astTypeToInternalType(ctor.Fields[0].Type)
					if recordType != nil {
						e.RegisterTypeAlias(typeName, recordType)
						// Only for field access: the ADT stays nominal
						// (M-V1-NOMINAL-TYPE-IDENTITY hard case h4c).
						if e.newtypeADTs == nil {
							e.newtypeADTs = make(map[string]bool)
						}
						e.newtypeADTs[typeName] = true
					}
				}
			}
		}

		// Type declarations don't produce code, return nil
		return nil, nil

	case *ast.RecordType:
		// M-FIX-RECORD-UPDATE: Register record type aliases for expansion during unification
		// This allows `type NPC = { pos: Pos, name: string }` to work with record update
		// When we have `{ npc | pos: ... }`, unification needs to expand NPC to its record type
		recordType := e.astTypeToInternalType(def)
		if rec, ok := recordType.(*types.TRecord); ok && hasDerivingEq {
			names := make([]string, 0, len(rec.Fields))
			for name := range rec.Fields {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				e.recordDerivedEqField(typeName, "field "+name, rec.Fields[name])
			}
		}
		if recordType != nil {
			e.RegisterTypeAlias(typeName, recordType)
			// M-XMOD-ALIAS-POLY: record the alias's type params (e.g. Box[a])
			// so applied uses (`Box[int]`) instantiate the body.
			e.RegisterTypeAliasParams(typeName, decl.TypeParams)
		}
		return nil, nil

	case *ast.TypeAlias:
		// M-BUGFIX: Register type alias for expansion during unification
		// This fixes: `type Coord = {x: int, y: int}` with `IsoTile(tile: Coord)`
		targetType := e.astTypeToInternalType(def.Target)
		if hasDerivingEq {
			e.recordDerivedEqField(typeName, "its definition", targetType)
		}
		if targetType != nil {
			e.RegisterTypeAlias(typeName, targetType)
			// M-XMOD-ALIAS-POLY: record the alias's type params (e.g. Ident[a],
			// Pair[a,b]) so applied uses instantiate the body.
			e.RegisterTypeAliasParams(typeName, decl.TypeParams)
		}
		return nil, nil

	default:
		return nil, fmt.Errorf("unknown type definition: %T", def)
	}
}

// elaborateFuncDecl handles function declarations
func (e *Elaborator) elaborateFuncDecl(fn *ast.FuncDecl) (decl core.CoreExpr, err error) {
	// Debug trace entry
	if os.Getenv("DEBUG_PARAM_ANNOTS") != "" {
		fmt.Fprintf(os.Stderr, "[DEBUG] elaborateFuncDecl called for %s, params=%d\n", fn.Name, len(fn.Params))
	}

	// Convert to lambda
	// M-CAPABILITY-BUDGETS: Copy effect annotations from FuncDecl to Lambda
	lambda := &ast.Lambda{
		Params:  fn.Params,
		Body:    fn.Body,
		Effects: fn.Effects, // Preserve effect annotations including budgets
		Pos:     fn.Pos,
	}

	// #2273: the signature's type variables are in scope (and rigid) for the
	// body and the annotations below.
	sig := e.openSignature(fn)
	var value core.CoreExpr
	defer func() { e.closeSignature(sig, value) }()
	value, err = e.normalizeLambda(lambda)
	if err != nil {
		return nil, err
	}

	// normalizeLambda recorded the parameter annotations; the return type is
	// not part of ast.Lambda, so record the full signature here.
	if coreLambda, ok := value.(*core.Lambda); ok {
		e.recordSignatureAnnots(coreLambda, fn.Params, fn.ReturnType, false)
	}

	// Wrap in let rec if recursive
	return &core.LetRec{
		CoreNode: e.makeNode(fn.Position()),
		Bindings: []core.RecBinding{{Name: fn.Name, Value: value}},
		Body:     &core.Var{CoreNode: e.makeNode(fn.Position()), Name: fn.Name},
	}, nil
}

// astTypeToInternalType converts an AST type to an internal types.Type
// M-BUGFIX: Used for type alias registration during elaboration
func (e *Elaborator) astTypeToInternalType(t ast.Type) types.Type {
	if t == nil {
		return nil
	}

	switch typ := t.(type) {
	case *ast.SimpleType:
		switch typ.Name {
		case "int":
			return types.TInt
		case "float":
			return types.TFloat
		case "string":
			return types.TString
		case "bool":
			return types.TBool
		case "()", "unit":
			return types.TUnit
		case "bytes":
			return types.TBytes
		default:
			// Expand function aliases (and non-newtype record aliases carrying
			// synthetic effect-row tails, #2547) with fresh per-use tails so
			// two uses of the same alias cannot share/pollute one tail variable.
			if alias, ok := e.typeAliases[typ.Name]; ok && !e.newtypeADTs[typ.Name] && len(e.aliasParams[typ.Name]) == 0 {
				if fn, isFn := alias.(*types.TFunc2); isFn {
					return e.freshenAliasEffectTails(fn)
				}
				if rec, isRec := alias.(*types.TRecord); isRec && hasSyntheticEffectTail(rec) {
					if freshed, ok := e.freshenAliasEffectTails(rec).(*types.TRecord); ok {
						if freshed.TypeName == "" {
							cp := *freshed
							cp.TypeName = typ.Name
							return &cp
						}
						return freshed
					}
				}
			}
			// Type constructor (e.g., user-defined ADT), qualified by the module
			// that declares it (M-V1-NOMINAL-TYPE-IDENTITY §4.3).
			return e.simpleType(typ.Name, typ.Pos)
		}

	case *ast.TypeVar:
		// M-FIX-FLOAT-OP: Handle type variables in function type annotations
		// e.g., in `func map[a,b](f: (a) -> b, ...)` the `a` and `b` are TypeVars
		// #2273: a variable of an enclosing signature is that (rigid) variable.
		if unique, ok := e.lookupSigTyvar(typ.Name); ok {
			e.noteNestedUse(unique, typ.Pos)
			return &types.TVar2{Name: unique, Kind: types.Star}
		}
		return &types.TVar2{Name: typ.Name, Kind: types.Star}

	case *ast.RecordType:
		// Convert record type to TRecord or TRecordOpen
		fields := make(map[string]types.Type)
		for _, field := range typ.Fields {
			fields[field.Name] = e.astTypeToInternalType(field.Type)
		}
		// M-GAP4: If row variable present, create open record type
		if typ.Row != nil {
			// types.RecordRow, the value kind every other record row carries.
			// A *KRow here did not Equal it (KRow.Equals matches the value
			// type), so a user-written `| r` met the checker's own record row
			// as "r has kind Row Record, but r has kind Row Record", and the
			// interface cache could not marshal the kind (#2221).
			rowName := typ.Row.Name
			if unique, ok := e.lookupSigTyvar(rowName); ok {
				rowName = unique // #2273: an enclosing signature's row variable
			}
			rowVar := &types.RowVar{Name: rowName, Kind: types.RecordRow}
			return &types.TRecordOpen{Fields: fields, Row: rowVar}
		}
		return &types.TRecord{Fields: fields}

	case *ast.ListType:
		return &types.TList{Element: e.astTypeToInternalType(typ.Element)}

	case *ast.ArrayType:
		return &types.TArray{Element: e.astTypeToInternalType(typ.Element)}

	case *ast.TupleType:
		elements := make([]types.Type, len(typ.Elements))
		for i, elem := range typ.Elements {
			elements[i] = e.astTypeToInternalType(elem)
		}
		return &types.TTuple{Elements: elements}

	case *ast.FuncType:
		params := make([]types.Type, len(typ.Params))
		for i, p := range typ.Params {
			params[i] = e.astTypeToInternalType(p)
		}
		// Use an open effect row when the annotation doesn't specify effects.
		// A nil/closed row would mean "no effects allowed", which breaks
		// unification with functions that have effects like AI, IO, FS.
		e.freshVarNum++
		openEffectRow := &types.Row{
			Kind:   types.EffectRow,
			Labels: make(map[string]types.Type),
			Tail:   &types.RowVar{Name: fmt.Sprintf("ε_annot%d", e.freshVarNum), Kind: types.EffectRow},
		}
		concreteContract := false
		if typ.Effects != nil && len(typ.Effects) == 0 {
			// An explicitly empty callback contract is pure, not polymorphic.
			// Keep it closed so an effectful value cannot enter via a tail.
			openEffectRow = types.EmptyEffectRow()
			concreteContract = true
		} else if len(typ.Effects) > 0 {
			annotated, err := types.ElaborateEffectRowWithBudgets(typ.Effects)
			if err != nil {
				e.typeAnnotationErr = fmt.Errorf("invalid function effect annotation: %w", err)
				return nil
			}
			concreteContract = annotated.Tail == nil
			if annotated.Tail == nil {
				annotated.Tail = openEffectRow.Tail
			}
			openEffectRow = annotated
		}
		return &types.TFunc2{
			Params:                 params,
			EffectRow:              openEffectRow,
			ConcreteEffectContract: concreteContract,
			ContractLabels:         concreteContractLabels(typ.Effects != nil, openEffectRow),
			ImplicitEffectContract: typ.Effects == nil,
			Return:                 e.astTypeToInternalType(typ.Return),
		}

	case *ast.TypeApp:
		// M-TAPP-FIX: Handle type application (e.g., Option[int], Result[T, E])
		// Convert to internal TApp type with constructor and args
		args := make([]types.Type, len(typ.Args))
		for i, arg := range typ.Args {
			args[i] = e.astTypeToInternalType(arg)
		}
		return &types.TApp{
			Constructor: e.typeCon(typ.Constructor, typ.Pos),
			Args:        args,
		}

	case *ast.LabelledType:
		// IFC label/refinement — strip label metadata, use base type for structural operations.
		return e.astTypeToInternalType(typ.Base)

	default:
		// Unknown type - return nil (will be handled gracefully)
		return nil
	}
}

// concreteContractLabels is the contract a callback annotation wrote
// (nil for annotation-less arrows), kept on the type through substitution
// (#2525, M-EFFECT-CALLBACK-TAIL-OWNERSHIP).
func concreteContractLabels(explicit bool, row *types.Row) []string {
	if !explicit {
		return nil
	}
	return types.ContractLabelsOf(row)
}

func hasSyntheticEffectTail(t types.Type) bool {
	for _, name := range types.FreeEffectRowVarNames(t) {
		if strings.HasPrefix(name, "ε_annot") {
			return true
		}
	}
	return false
}

// freshenAliasEffectTails replaces every synthetic `ε_annot*` effect-row tail
// in an alias body with a fresh per-use tail (#2547), so one use's binding
// cannot pollute another use of the same alias.
func (e *Elaborator) freshenAliasEffectTails(t types.Type) types.Type {
	names := types.FreeEffectRowVarNames(t)
	if len(names) == 0 {
		return t
	}
	subs := make(map[string]types.Type, len(names))
	for _, name := range names {
		if !strings.HasPrefix(name, "ε_annot") {
			continue
		}
		e.freshVarNum++
		subs[name] = &types.Row{
			Kind:   types.EffectRow,
			Labels: make(map[string]types.Type),
			Tail:   &types.RowVar{Name: fmt.Sprintf("ε_annot%d", e.freshVarNum), Kind: types.EffectRow},
		}
	}
	if len(subs) == 0 {
		return t
	}
	return t.Substitute(subs)
}
