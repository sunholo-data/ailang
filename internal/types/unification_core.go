package types

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	aliasTailFreshCounter atomic.Uint64
	tconAliasScope        sync.Map // map[*TCon]uint64 — stable per-occurrence scope for synthetic ε_annot* tails (#2547)
)

// freshenSyntheticEffectTails replaces every synthetic `ε_annot*` effect-row
// tail in an expanded record alias with a scope-stable tail keyed by the
// originating *TCon occurrence (#2547). Two distinct annotation sites (e.g.
// `let w1: W` and `let w2: W`) get distinct *TCon pointers and therefore
// distinct tails, while repeated expansions of the same *TCon (during binding
// and field projection) produce the exact same tail variable.
func freshenSyntheticEffectTails(con *TCon, t Type) Type {
	names := FreeEffectRowVarNames(t)
	if len(names) == 0 {
		return t
	}
	var hasSynth bool
	for _, name := range names {
		if strings.HasPrefix(name, "ε_annot") {
			hasSynth = true
			break
		}
	}
	if !hasSynth {
		return t
	}
	var scope uint64
	if v, ok := tconAliasScope.Load(con); ok {
		scope = v.(uint64)
	} else {
		candidate := aliasTailFreshCounter.Add(1)
		actual, _ := tconAliasScope.LoadOrStore(con, candidate)
		scope = actual.(uint64)
	}
	subs := make(map[string]Type, len(names))
	for _, name := range names {
		if !strings.HasPrefix(name, "ε_annot") {
			continue
		}
		subs[name] = &Row{
			Kind:   EffectRow,
			Labels: make(map[string]Type),
			Tail:   &RowVar{Name: fmt.Sprintf("%s_s%d", name, scope), Kind: EffectRow},
		}
	}
	return t.Substitute(subs)
}

// Substitution maps variable names to types
type Substitution map[string]Type

// Unifier handles type unification with occurs check
type Unifier struct {
	rowUnifier    *RowUnifier
	depth         int // Track recursion depth for cycle detection
	rowVarCounter int // M-FIX-NESTED-RECORD-LIST: Counter for generating unique row variable names
	// aliasEnv maps type alias names to their underlying types
	// M-BUGFIX: Used to expand aliases during unification (e.g., Coord -> {x: int, y: int})
	// Keyed by NominalKey(defining module, name) (M-V1-NOMINAL-TYPE-IDENTITY):
	// an alias expands only the TCon of its own module.
	aliasEnv map[string]Type
	// newtypes: aliasEnv keys that are single-constructor ADTs wrapping a
	// record (M-STREAM-DX/M4), registered as aliases only for field access.
	// They never expand: the ADT keeps its nominal identity against other
	// TCons (M-V1-NOMINAL-TYPE-IDENTITY hard case h4c) and against records
	// (#2239). Field access projects through aliasEnv (newtypeBody).
	newtypes map[string]bool
	// aliasParams maps parameterized-alias names to their ordered param names
	// (M-XMOD-ALIAS-POLY). Missing entry = nullary alias. Used by expandAlias to
	// instantiate an APPLIED alias (`Box[int]`) via Body.Substitute(param->arg),
	// keyed STRICTLY on aliasEnv membership so real ADTs stay nominal.
	aliasParams map[string][]string
	// aliasArityErr latches a coded TC_ALIAS_ARITY_001 diagnostic raised by
	// expandAlias when an applied alias has the wrong number of type arguments
	// (M-XMOD-ALIAS-POLY). expandAlias returns Type (4 call sites) and cannot
	// itself return an error, so Unify checks this immediately after expanding.
	aliasArityErr error
	// aliasCaptures: imported aliases whose bodies a local type name would
	// capture (M-TYPE-NAME-SHADOW, alias_capture.go); expanding one latches.
	aliasCaptures map[string]string
	// M-DX11-PHASE2: Debug sink for emitting OnSubstitute events during unification
	debugSink TypeDebugSink
	// Incremental var-chain tracking for SolveConstraints (#2903): records
	// variable names bound to another TVar/TVar2 so path compression visits
	// only active chains instead of scanning the entire Substitution map.
	trackVarChains      bool
	pendingVarChainKeys []string
	tvarWrites          uint64
	// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0): constructor → ADT-name
	// registry. When set, the unifier surfaces a prescriptive error when
	// a tagged-union ADT fails to unify with TRecordOpen (the row
	// produced by `expr.field` access). Without this, the user gets
	// "cannot unify type constructor X with *types.TRecordOpen" — true
	// but unhelpful. With it: a `match { Ok(x) => ..., Err(e) => ... }`
	// template using actual constructor names.
	constructorTypes map[string]string
	// adtTypeParams maps NominalKey(module, name) -> declared type parameter count,
	// used by unifyTypeApps to report the correct direction in arity mismatches (#2301).
	adtTypeParams map[string]int
	// work bounds the unifications of one declaration (type_size.go); nil
	// leaves this unifier unbounded.
	work *unifyWork
	// aliasEquiv memoises which pairs of aliases expand to the same type
	// (unification_alias_pairs.go).
	aliasEquiv map[[2]string]bool
	canon      *typeCanon // structural argument numbers (sameArgument)
}

// SetADTTypeParams wires the ADT arity table so unifyTypeApps can report
// expected vs actual type argument counts in the right direction (#2301).
func (u *Unifier) SetADTTypeParams(params map[string]int) {
	u.adtTypeParams = params
}

// SetConstructorTypes wires the ADT registry the unifier needs to
// produce the M-TYPECHECK-NO-AUTO-UNWRAP-RESULT prescriptive error.
// Called by CoreTypeChecker during inference setup. Safe to leave nil
// (the gate short-circuits to the legacy generic error message).
func (u *Unifier) SetConstructorTypes(ctors map[string]string) {
	u.constructorTypes = ctors
}

// freshRowVarName generates a unique row variable name (M-FIX-NESTED-RECORD-LIST)
// This prevents nested records from sharing the same "ρ_empty" variable
func (u *Unifier) freshRowVarName() string {
	u.rowVarCounter++
	return fmt.Sprintf("ρ_empty_%d", u.rowVarCounter)
}

// Maximum recursion depth before we assume a cycle
const maxUnifyDepth = 1000

// NewUnifier creates a new unifier
func NewUnifier() *Unifier {
	u := &Unifier{
		rowUnifier: NewRowUnifier(),
		depth:      0,
		aliasEnv:   nil,             // No alias expansion by default
		debugSink:  NoOpDebugSink{}, // M-DX11-PHASE2: Default to no-op (zero overhead)
	}
	// M-FIX-NESTED-RECORD-LIST: Set parent reference for row unification
	u.rowUnifier.SetParentUnifier(u)
	return u
}

// NewUnifierWithAliases creates a unifier with type alias expansion support
// M-BUGFIX: This allows ADT variants with alias parameters to work correctly
func NewUnifierWithAliases(aliases map[string]Type) *Unifier {
	return NewUnifierWithAliasesAndParams(aliases, nil)
}

// NewUnifierWithAliasesAndParams creates a unifier with type alias expansion
// support that ALSO instantiates parameterized aliases (M-XMOD-ALIAS-POLY).
// aliasParams maps a parameterized alias name to its ordered param names; a
// missing entry means the alias is nullary. Passing nil params degrades to the
// nullary-only behaviour of NewUnifierWithAliases.
func NewUnifierWithAliasesAndParams(aliases map[string]Type, aliasParams map[string][]string) *Unifier {
	u := &Unifier{
		rowUnifier:  NewRowUnifier(),
		depth:       0,
		aliasEnv:    aliases,
		aliasParams: aliasParams,
		debugSink:   NoOpDebugSink{}, // M-DX11-PHASE2: Default to no-op (zero overhead)
	}
	// M-FIX-NESTED-RECORD-LIST: Set parent reference for row unification
	u.rowUnifier.SetParentUnifier(u)
	return u
}

// SetDebugSink sets the debug sink for OnSubstitute events during unification.
// M-DX11-PHASE2: Called by InferenceContext/CoreTypeChecker to wire debugging.
func (u *Unifier) SetDebugSink(sink TypeDebugSink) {
	if sink == nil {
		u.debugSink = NoOpDebugSink{}
	} else {
		u.debugSink = sink
	}
}

// isRecordish reports whether t is a record type (TC_NEWTYPE_001 names a
// newtype ADT meeting one).
func isRecordish(t Type) bool {
	switch t.(type) {
	case *TRecord, *TRecordOpen, *TRecord2:
		return true
	}
	return false
}

// SetNewtypes installs the set of newtype-ADT alias keys.
func (u *Unifier) SetNewtypes(n map[string]bool) { u.newtypes = n }

// expandAlias expands a type alias to its underlying type if applicable
// M-BUGFIX: Handles type aliases like `type Coord = {x: int, y: int}`
// M-CROSS-MODULE: When expanding TCon to TRecord, preserve the type name
// A newtype-record ADT is registered in aliasEnv (for its field projection and
// cross-module interfaces) but is never expanded: it is nominal (#2239).
func (u *Unifier) expandAlias(t Type) Type {
	if u.aliasEnv == nil && u.aliasCaptures == nil {
		return t
	}
	// M-XMOD-ALIAS-CHAIN: iterate to a fixpoint so chained aliases resolve
	// (`type Ref = Id; type Id = int` → Ref expands through Id to int). The
	// `seen` set guards against self/mutual cycles (`type A = A`) so a bad
	// alias declaration can't spin the unifier forever — we stop and return
	// the last TCon, letting unification report a normal mismatch.
	var seen map[string]bool
	for {
		// M-XMOD-ALIAS-POLY: an APPLIED alias reaches unification as a *TApp
		// whose head constructor is the alias TCon (e.g. Box[int] =
		// TApp{TCon("Box"), [int]}). Instantiate it by substituting the alias's
		// declared params with the applied args, keyed STRICTLY on aliasEnv
		// membership — so genuine parameterized ADTs (Option[a], Result[a,b],
		// user `type Tree[a]`), whose head TCon is NOT in aliasEnv, are returned
		// unchanged and stay nominal. This is the critical non-regression.
		if app, ok := t.(*TApp); ok {
			head, args := decomposeApp(app)
			headCon, isCon := head.(*TCon)
			if !isCon {
				return t
			}
			headKey := headCon.KeyOf()
			body, isAlias := u.aliasEnv[headKey]
			if !isAlias {
				u.latchAliasCapture(headKey) // M-TYPE-NAME-SHADOW
				return t                     // not an alias head → real ADT / type application, stay nominal
			}
			params := u.aliasParams[headKey] // nil for a nullary alias
			if len(args) != len(params) {
				// Arity mismatch: applied a k-arg alias with the wrong count
				// (includes applying a nullary alias with any args). Latch a
				// coded, directional diagnostic for Unify to surface.
				u.aliasArityErr = fmt.Errorf("%s", aliasArityMismatchMsg(headCon.Name, len(params), len(args)))
				return t
			}
			if seen[headKey] {
				return t // cycle detected (e.g. `type A[x] = A[x]`) — stop expanding
			}
			if seen == nil {
				seen = make(map[string]bool)
			}
			seen[headKey] = true
			// Substitute params[i] -> args[i] throughout the body via the
			// Type.Substitute(map) method (TVar2.Substitute keys by name), which
			// recurses through record/tuple/function bodies. Continue the fixpoint
			// loop on the result so alias chains and the record-TypeName terminal
			// path below still fire.
			subs := make(map[string]Type, len(params))
			for i, p := range params {
				subs[p] = args[i]
			}
			t = body.Substitute(subs)
			if rec, ok := t.(*TRecord); ok && (rec.TypeName == "" || (rec.TypeName == headCon.Name && rec.TypeModule == "" && headCon.Module != "")) {
				typeName := rec.TypeName
				if typeName == "" {
					typeName = headCon.Name
				}
				typeModule := rec.TypeModule
				if typeModule == "" {
					typeModule = headCon.Module
				}
				return &TRecord{
					Fields:     rec.Fields,
					Row:        rec.Row,
					TypeName:   typeName,
					TypeModule: typeModule,
				}
			}
			continue
		}

		con, ok := t.(*TCon)
		if !ok {
			return t
		}
		conKey := con.KeyOf()
		target, exists := u.aliasEnv[conKey]
		if !exists {
			u.latchAliasCapture(conKey) // M-TYPE-NAME-SHADOW
			return t
		}
		if u.newtypes[conKey] {
			return t // a newtype ADT stays nominal (#2239)
		}
		if seen[conKey] {
			return t // cycle detected — stop expanding
		}
		if seen == nil {
			seen = make(map[string]bool)
		}
		seen[conKey] = true

		// M-CROSS-MODULE / SOUND-1: If target is a TRecord, stamp (TypeModule, TypeName)
		// so nominal type identity is preserved through unification. A record is
		// terminal — no further alias to chase.
		if rec, ok := target.(*TRecord); ok {
			typeName := rec.TypeName
			if typeName == "" {
				typeName = con.Name
			}
			typeModule := rec.TypeModule
			if typeModule == "" && (rec.TypeName == "" || rec.TypeName == con.Name) {
				typeModule = con.Module
			}
			out := &TRecord{
				Fields:     rec.Fields,
				Row:        rec.Row,
				TypeName:   typeName,
				TypeModule: typeModule,
			}
			if freshed, ok := freshenSyntheticEffectTails(con, out).(*TRecord); ok {
				return freshed
			}
			return out
		}
		t = target // keep expanding if target is itself an alias TCon
	}
}

// Unify attempts to unify two types, returning an updated substitution
func (u *Unifier) Unify(t1, t2 Type, sub Substitution) (Substitution, error) {
	// M-WASM-TYPECHECK-LIMITS: wall-clock budget guard. No-op on native;
	// on WASM this aborts with a structured WasmTypeCheckerBudgetExceededError
	// when the loadModule call has exceeded its time budget (set by
	// BeginWasmTypeCheck in the WASM bridge). Placed here because Unify is
	// the hot recursive path that hung the browser on citizen.ail in
	// cognitive_commons; inferCore-only guard missed it. See
	// design_docs/planned/v0_22_0/m-wasm-typecheck-limits.md.
	if err := checkWasmBudget(); err != nil {
		return nil, err
	}

	u.work.step()

	// Depth check to catch infinite recursion
	u.depth++
	defer func() { u.depth-- }()

	if u.depth > maxUnifyDepth {
		// A type nested this deep — written so (a 1100-deep list annotation,
		// #2327's sibling), or cyclic — is TC_TYPE_SIZE_001 at the declaration
		// boundary (recoverLatentDataDepth), not a crash of check or the LSP.
		w := typeTooLarge{what: "this declaration", detail: fmt.Sprintf("its types nest more than %d deep (unifying %T with %T)", maxUnifyDepth, t1, t2)}
		if u.work != nil {
			w.pos = positionString(u.work.pos)
		}
		panic(w)
	}

	// Apply current substitution with cycle detection
	t1 = ApplySubstitution(sub, t1)
	t2 = ApplySubstitution(sub, t2)

	// M-FIX-FLOAT-OP: Guard against nil types after substitution
	if t1 == nil || t2 == nil {
		return nil, fmt.Errorf("cannot unify nil types: t1=%v, t2=%v", t1, t2)
	}

	// M-TAINT-TYPES (M7): IFC labels are projection metadata — they do not
	// affect type structure and never participate in unification. Strip
	// either side's label and recurse on the inner type. Cross-module label
	// flow analysis happens elsewhere (CheckSinkRefinement, etc.).
	if _, isLabelled := t1.(*TLabelled); isLabelled {
		return u.Unify(StripLabel(t1), t2, sub)
	}
	if _, isLabelled := t2.(*TLabelled); isLabelled {
		return u.Unify(t1, StripLabel(t2), sub)
	}

	// #2329: equivalent aliases applied to the same arguments expand to the
	// same type, which unifies with itself and binds nothing.
	if u.sameAliasApplication(t1, t2) {
		return sub, nil
	}

	// M-BUGFIX: Expand type aliases before unification
	// This allows `type Coord = {x: int, y: int}` to unify with {x: int, y: int}
	// M-V1-NOMINAL-TYPE-IDENTITY / #2239: real aliases expand on both sides; a
	// newtype-record ADT never does — it is not its record. Field access on one
	// is a projection decided by the deferred field-access constraint
	// (field_access_deferred.go), never a unification with a record.
	t1 = u.expandAlias(t1)
	t2 = u.expandAlias(t2)
	if err := u.newtypeRecordMismatch(t1, t2); err != nil {
		return nil, err
	}

	// M-XMOD-ALIAS-POLY: surface a latched arity diagnostic from expandAlias
	// (an applied alias with the wrong number of type arguments). Clear it so a
	// later successful unification isn't poisoned by a stale error.
	if u.aliasArityErr != nil {
		err := u.aliasArityErr
		u.aliasArityErr = nil
		return nil, err
	}

	noteNominal(t1)
	noteNominal(t2)

	// Check if already equal with cycle detection
	if SafeEquals(t1, t2) {
		// M-TYPENAME-NESTED-PROPAGATION: Even when types are "equal", propagate TypeName
		// SafeEquals doesn't check TypeName, so two TRecords with same fields but
		// different TypeNames will be considered equal. We still need to propagate
		// TypeName between them to ensure codegen knows the nominal type.
		// This must be recursive to handle nested records.
		propagateTypeNameRecursive(t1, t2)
		return sub, nil
	}

	switch t1 := t1.(type) {
	case *TVar2:
		// Type variable unification
		if u.occurs(t1.Name, t2, t1.Kind) {
			return nil, fmt.Errorf("%s: occurs check failed: %s occurs in %s (an infinite type)", TC_OCCURS, t1.Name, displayType(t2))
		}
		if !u.kindsCompatible(t1.Kind, GetKind(t2)) {
			return nil, fmt.Errorf("kind mismatch: variable %s has kind %s, but %s has kind %s",
				t1.Name, t1.Kind, displayType(t2), GetKind(t2))
		}
		sub[t1.Name] = t2
		if u.trackVarChains {
			u.tvarWrites++
			if varNameOf(t2) != "" {
				u.pendingVarChainKeys = append(u.pendingVarChainKeys, t1.Name)
			}
		}
		// M-DX11-PHASE2: Emit OnSubstitute event when type variable is bound
		u.debugSink.OnSubstitute(t1, t2)
		return sub, nil

	case *RowVar:
		// Row variable unification
		if u.occurs(t1.Name, t2, t1.Kind) {
			return nil, fmt.Errorf("%s: occurs check failed: row variable %s occurs in %s (an infinite type)", TC_OCCURS, t1.Name, displayType(t2))
		}
		if !u.kindsCompatible(t1.Kind, GetKind(t2)) {
			return nil, fmt.Errorf("kind mismatch: row variable %s has kind %s, but %s has kind %s",
				t1.Name, t1.Kind, displayType(t2), GetKind(t2))
		}
		sub[t1.Name] = t2
		if u.trackVarChains && varNameOf(t2) != "" {
			u.tvarWrites++
			u.pendingVarChainKeys = append(u.pendingVarChainKeys, t1.Name)
		}
		// M-DX11-PHASE2: Emit OnSubstitute event when row variable is bound
		u.debugSink.OnSubstitute(t1, t2)
		return sub, nil

	case *Row:
		// Row unification
		if t2Row, ok := t2.(*Row); ok {
			return u.rowUnifier.UnifyRows(t1, t2Row, sub)
		}
		if t2Var, ok := t2.(*RowVar); ok {
			// Swap and retry
			return u.Unify(t2Var, t1, sub)
		}
		// M-FIX-RECORD-UPDATE: Handle TVar2 with row kind
		if t2Var, ok := t2.(*TVar2); ok {
			// Check if it's a row variable (has row kind)
			if _, isRowKind := t2Var.Kind.(*KRow); isRowKind {
				// Swap and retry as row variable
				return u.Unify(t2Var, t1, sub)
			}
		}
		return nil, fmt.Errorf("cannot unify row with %s", displayType(t2))

	case *TCon:
		// Type constructor unification
		if t2Con, ok := t2.(*TCon); ok {
			if NominalSame(t1, t2Con) {
				return sub, nil
			}
			if err := checkNominalPair(t1, t2Con); err != nil {
				return nil, err
			}
			if t1.Name == t2Con.Name {
				return nil, fmt.Errorf("%s", nominalMismatchMsg(t2Con, t1))
			}
			return nil, fmt.Errorf("cannot unify type constructors: %s vs %s", t1.Name, t2Con.Name)
		}
		if t2Var, ok := t2.(*TVar2); ok {
			// Swap and retry
			return u.Unify(t2Var, t1, sub)
		}
		// Handle TCon vs TRecord — expand type alias and retry structurally.
		// type Usage = { ... } creates TCon("Usage") which must unify with
		// TRecord{...} when the alias is transparent (not opaque).
		// The reverse (TRecord vs TCon) is already handled in unifyRecords.
		if _, ok := t2.(*TRecord); ok {
			expanded := u.expandAlias(t1)
			if expanded != nil && expanded != t1 {
				return u.Unify(expanded, t2, sub)
			}
		}
		// M-TAPP-FIX: Handle TCon vs TApp - swap and let unifyTypeApps handle it
		// This allows TApp(Option, [a]) to unify with TCon(Option) when
		// the TCon represents the same parameterized type
		if t2App, ok := t2.(*TApp); ok {
			return u.unifyTypeApps(t2App, t1, sub)
		}
		// M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0): if t1 is a tagged-
		// union ADT and t2 is TRecordOpen, the user wrote `expr.field`
		// where `expr` is a Result/Option/multi-variant value. Surface
		// the prescriptive match template instead of the generic
		// "cannot unify type constructor X with *types.TRecordOpen".
		if recOpen, ok := t2.(*TRecordOpen); ok && isTaggedUnion(t1, u.constructorTypes) {
			return nil, makeUnificationTaggedUnionError(t1, recOpen, u.constructorTypes)
		}
		return nil, fmt.Errorf("cannot unify %s with %s", describeTCon(t1), displayType(t2))

	case *TFunc2:
		return u.unifyFunctions(t1, t2, sub)

	case *TList:
		return u.unifyLists(t1, t2, sub)

	case *TArray:
		return u.unifyArrays(t1, t2, sub)

	case *TMap:
		return u.unifyMaps(t1, t2, sub)

	case *TTuple:
		return u.unifyTuples(t1, t2, sub)

	case *TRecord2:
		return u.unifyRecord2(t1, t2, sub)

	case *TRecord:
		return u.unifyRecord(t1, t2, sub)

	case *TRecordOpen:
		return u.unifyRecordOpen(t1, t2, sub)

	case *TApp:
		return u.unifyTypeApps(t1, t2, sub)

	default:
		// Unhandled type - no more compatibility for old type system
		return nil, fmt.Errorf("unhandled type in unification: %T", t1)
	}
}

// kindsCompatible checks if two kinds are compatible for unification
func (u *Unifier) kindsCompatible(k1, k2 Kind) bool {
	return k1.Equals(k2)
}

// propagateTypeNameRecursive propagates TypeName between two structurally equal types.
// M-TYPENAME-NESTED-PROPAGATION: This is called when SafeEquals returns true but
// the types may have different TypeName values. We need to propagate TypeName
// recursively through all nested TRecord types.
func propagateTypeNameRecursive(t1, t2 Type) {
	visited := getTypeBoolMap()
	defer putTypeBoolMap(visited)
	propagateTypeNameWithVisited(t1, t2, visited)
}

func propagateTypeNameWithVisited(t1, t2 Type, visited map[Type]bool) {
	// Prevent infinite recursion for cyclic types
	if visited[t1] || visited[t2] {
		return
	}
	visited[t1] = true
	visited[t2] = true

	// Handle TRecord types - propagate TypeName
	if t1Rec, ok := t1.(*TRecord); ok {
		if t2Rec, ok := t2.(*TRecord); ok {
			// Propagate (TypeModule, TypeName) between the two records
			if t1Rec.TypeName == "" && t2Rec.TypeName != "" {
				t1Rec.TypeName = t2Rec.TypeName
				t1Rec.TypeModule = t2Rec.TypeModule
			} else if t2Rec.TypeName == "" && t1Rec.TypeName != "" {
				t2Rec.TypeName = t1Rec.TypeName
				t2Rec.TypeModule = t1Rec.TypeModule
			} else if t1Rec.TypeName == t2Rec.TypeName {
				if t1Rec.TypeModule == "" && t2Rec.TypeModule != "" {
					t1Rec.TypeModule = t2Rec.TypeModule
				} else if t2Rec.TypeModule == "" && t1Rec.TypeModule != "" {
					t2Rec.TypeModule = t1Rec.TypeModule
				}
			}

			// Recursively propagate to nested field types
			for fieldName, fieldType1 := range t1Rec.Fields {
				if fieldType2, exists := t2Rec.Fields[fieldName]; exists {
					propagateTypeNameWithVisited(fieldType1, fieldType2, visited)
				}
			}
		}
	}

	// Handle other container types that may have nested TRecords
	switch typ1 := t1.(type) {
	case *TList:
		if typ2, ok := t2.(*TList); ok {
			propagateTypeNameWithVisited(typ1.Element, typ2.Element, visited)
		}
	case *TArray:
		if typ2, ok := t2.(*TArray); ok {
			propagateTypeNameWithVisited(typ1.Element, typ2.Element, visited)
		}
	case *TMap:
		if typ2, ok := t2.(*TMap); ok {
			propagateTypeNameWithVisited(typ1.Key, typ2.Key, visited)
			propagateTypeNameWithVisited(typ1.Value, typ2.Value, visited)
		}
	case *TTuple:
		if typ2, ok := t2.(*TTuple); ok {
			for i := range typ1.Elements {
				if i < len(typ2.Elements) {
					propagateTypeNameWithVisited(typ1.Elements[i], typ2.Elements[i], visited)
				}
			}
		}
	case *TFunc2:
		if typ2, ok := t2.(*TFunc2); ok {
			for i := range typ1.Params {
				if i < len(typ2.Params) {
					propagateTypeNameWithVisited(typ1.Params[i], typ2.Params[i], visited)
				}
			}
			propagateTypeNameWithVisited(typ1.Return, typ2.Return, visited)
		}
	}
}
