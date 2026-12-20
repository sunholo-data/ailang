package types

import (
	"fmt"
	"sort"
	"strings"
)

// Dict represents method implementations for a type class instance
// For now, we store method names - actual implementations will be in evaluator
type Dict = map[string]string // Method name -> implementation identifier

// ClassInstance represents a type class instance with its methods
type ClassInstance struct {
	ClassName string   // e.g., "Num", "Ord", "Eq"
	TypeHead  Type     // Monomorphic type for v1 (TInt, TFloat, etc.)
	Dict      Dict     // Method implementations
	Super     []string // Superclasses this instance provides (e.g., Ord provides Eq)
	// Structural marks an Eq instance synthesized from its parts
	// (M-EQ-DERIVE-CONTAINERS); it resolves to StructuralEqTypeName at runtime.
	Structural bool
}

// InstanceEnv manages type class instances with coherence checking
type InstanceEnv struct {
	instances map[string]*ClassInstance // Key: "ClassName:NormalizedType"
	defaults  map[string]Type           // Default types for ambiguous literals
	// eqRecordNames: NominalKey(module, name) of nominal types with an Eq
	// instance (SOUND-1). A record alias's TRecord carries (TypeModule, TypeName),
	// preventing cross-module bare-name collisions from hijacking Eq.
	eqRecordNames map[string]bool
	// eqRecordBareNames: bare names registered in eqRecordNames, consulted ONLY
	// when a unit test constructs a TRecord with TypeModule == "".
	eqRecordBareNames map[string]bool
	// typeDeclSites: NominalKey -> "file:line" of the type's declaration, for
	// the missing-Eq diagnostic only (instances_eq_hint.go).
	typeDeclSites map[string]typeDeclSite
}

// NewInstanceEnv creates a new empty instance environment
func NewInstanceEnv() *InstanceEnv {
	return &InstanceEnv{
		instances: make(map[string]*ClassInstance),
		defaults:  make(map[string]Type),
	}
}

// Add adds an instance to the environment with coherence checking
func (env *InstanceEnv) Add(inst *ClassInstance) error {
	key := canonicalKey(inst.ClassName, inst.TypeHead)
	if _, exists := env.instances[key]; exists {
		return fmt.Errorf("overlapping instance: %s[%s]", inst.ClassName, inst.TypeHead)
	}
	env.instances[key] = inst
	if c, ok := inst.TypeHead.(*TCon); ok && inst.ClassName == "Eq" {
		if env.eqRecordNames == nil {
			env.eqRecordNames = make(map[string]bool)
			env.eqRecordBareNames = make(map[string]bool)
		}
		env.eqRecordNames[NominalKey(c.Module, c.Name)] = true
		env.eqRecordBareNames[c.Name] = true
	}
	return nil
}

// Lookup finds an instance, including superclass derivation and Eq synthesis
// for containers (see instances_eq_synth.go)
func (env *InstanceEnv) Lookup(class string, typ Type) (*ClassInstance, error) {
	inst, err := env.lookup(class, typ, 0)
	if missing, ok := err.(*MissingInstanceError); ok {
		return nil, env.canonicalizeMissing(missing)
	}
	return inst, err
}

// lookup is Lookup at a synthesis depth; depth only grows through synthesizeEq.
func (env *InstanceEnv) lookup(class string, typ Type, depth int) (*ClassInstance, error) {
	// Direct lookup
	key := canonicalKey(class, typ)
	if inst, ok := env.instances[key]; ok {
		return inst, nil
	}

	// Superclass provision: Ord provides Eq
	if class == "Eq" {
		ordKey := canonicalKey("Ord", typ)
		if ordInst, ok := env.instances[ordKey]; ok {
			return deriveEqFromOrd(ordInst), nil
		}
		if inst, handled, err := env.synthesizeEq(typ, depth); handled {
			return inst, err
		}
	}

	typ = withoutFreeEffectTails(typ)
	return nil, &MissingInstanceError{
		Class: class,
		Type:  typ,
		Hint:  env.instanceHint(class, typ),
	}
}

// withoutFreeEffectTails closes every free effect-row tail in t, for display in
// a missing-instance error. Effects never decide an instance, and a lambda's row
// is opened with a solver tail (#1958 F-B) that means nothing to the reader:
// `Eq[[int -> int ! {...ρ6}]]` reads as `Eq[[int -> int]]`. Labels are kept.
// Cycle-safe: freeEffectRowVarsInType tracks visited types, and the
// substitution only replaces row tails.
func withoutFreeEffectTails(t Type) Type {
	free := freeEffectRowVarsInType(t)
	if len(free) == 0 {
		return t
	}
	sub := make(Substitution, len(free))
	for name := range free {
		sub[name] = &Row{Kind: EffectRow, Labels: map[string]Type{}}
	}
	return ApplySubstitution(sub, t)
}

// isInferVarName reports whether name is a fresh internal inference variable
// (`α1`, `α3`, ...) minted by InferenceContext.freshTypeVar / freshType.
func isInferVarName(name string) bool {
	rest, ok := strings.CutPrefix(name, "α")
	if !ok || len(rest) == 0 {
		return false
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return false
		}
	}
	return true
}

func inferVarDisplayName(i int) string {
	if i < 26 {
		return string(rune('a' + i))
	}
	return fmt.Sprintf("t%d", i-25)
}

// inferVarRenameSub builds a substitution renaming every internal inference
// variable (`α3`, `α4`, ...) in t to clean canonical names (`a`, `b`, ...),
// preserving author-written type variable names and avoiding collisions with
// them (#2377). Returns nil when t contains no internal inference variables.
func inferVarRenameSub(t Type) Substitution {
	if t == nil {
		return nil
	}
	tvs, _ := generalizableVars(t)
	if len(tvs) == 0 {
		return nil
	}
	used := make(map[string]bool, len(tvs))
	hasInfer := false
	for _, name := range tvs {
		if isInferVarName(name) {
			hasInfer = true
		} else {
			used[WrittenTypeVarNames(name)] = true
		}
	}
	if !hasInfer {
		return nil
	}
	sub := make(Substitution)
	next := 0
	for _, name := range tvs {
		if !isInferVarName(name) {
			continue
		}
		for {
			cand := inferVarDisplayName(next)
			next++
			if !used[cand] {
				used[cand] = true
				sub[name] = &TVar2{Name: cand, Kind: Star}
				break
			}
		}
	}
	return sub
}

// canonicalizeMissing rewrites internal inference variable names (`α3`, `α4`)
// in a MissingInstanceError and its hint to clean canonical names (`a`, `b`)
// consistently across both the outer type and any synthesized Eq leaf (#2377).
func (env *InstanceEnv) canonicalizeMissing(m *MissingInstanceError) *MissingInstanceError {
	if m == nil {
		return nil
	}
	sub := inferVarRenameSub(m.Type)
	if len(sub) == 0 {
		return m
	}
	typ := ApplySubstitution(sub, m.Type)
	if m.leaf == nil {
		return &MissingInstanceError{
			Class: m.Class,
			Type:  typ,
			Hint:  env.instanceHint(m.Class, typ),
		}
	}
	leaf := ApplySubstitution(sub, m.leaf)
	leafHint := env.instanceHint("Eq", leaf)
	return &MissingInstanceError{
		Class:    m.Class,
		Type:     typ,
		Hint:     fmt.Sprintf("Equality on %s needs == on %s, which has none. %s", typ, leaf, leafHint),
		leaf:     leaf,
		leafHint: leafHint,
	}
}

// actionableInstanceHint returns an AILANG-specific, fix-oriented hint for a missing
// type-class instance — the exact friction small models hit (applying arithmetic to a
// string → Num[string], int division → Fractional[int], etc.). M-AILANG-SEMANTIC-CONTEXT
// R1b: the diagnostic should tell the agent how to FIX it, not just that it's wrong, so
// it can recover from the message alone instead of grinding (the residual failure class).
func actionableInstanceHint(class string, typ Type) string {
	ts := displayType(typ)
	switch class {
	case "Num":
		switch ts {
		case "int", "float":
			// The type IS numeric — the instance is simply not in scope.
			return "Import std/prelude or define instance"
		case "string":
			return "Arithmetic operators (+, -, *, /) need numbers, but this is a string. To join strings use \"${a}${b}\" interpolation (or concat([a, b]) from std/string); to convert a string to a number use stringToInt; to print a number use show(n)."
		default:
			return fmt.Sprintf("Arithmetic operators (+, -, *, /) need a Num type; %s is not numeric. Convert it (e.g. stringToInt, intToFloat); to join strings use \"${a}${b}\" interpolation.", ts)
		}
	case "Fractional":
		if ts == "int" {
			// When a #2378 rule made the value an int, the type checker
			// appends which binding and where (numeric_diagnostics.go).
			return "A float is needed here (a float literal such as 0.5, or float division), but this value is an int: " +
				"convert it with intToFloat(x), or make it a float where it comes from."
		}
		return fmt.Sprintf("Float division (/) needs floats; %s is not Fractional. Convert ints with intToFloat, e.g. intToFloat(x) / intToFloat(y).", ts)
	case "Ord":
		return fmt.Sprintf("Comparisons (<, >, <=, >=) need an Ord instance; %s has none. Compare a supported type instead (int, float, string), e.g. a key field.", ts)
	case "Eq":
		return eqInstanceHint(typ, ts)
	}
	return "Import std/prelude or define instance"
}

// eqInstanceHint says how to FIX a missing Eq for the kind of type involved.
//
// Standard-mode evals feed this text to the model's one self-repair attempt, so it
// must be advice that works. (It once said "Import std/prelude", a module that does
// not exist.) Since M-EQ-DERIVE-CONTAINERS, lists, Option, Result, tuples and
// records declared `deriving (Eq)` HAVE == whenever their parts do; the container
// case is reported by synthesizeEq, which names the part that lacks Eq and then
// appends this hint for that part. So this text only covers genuinely non-Eq types.
func eqInstanceHint(typ Type, ts string) string {
	prefix := fmt.Sprintf("Equality (==, !=) is not defined on %s.", ts)
	switch t := typ.(type) {
	case *TFunc2:
		return prefix + " Functions have no ==: compare the values they produce instead."
	case *TRecord:
		if t.TypeName != "" {
			return prefix + fmt.Sprintf(" Record type %s was not declared with `deriving (Eq)`: add `deriving (Eq)` to `type %s = {...}` (when all fields support ==), or compare specific fields, e.g. a.id == b.id.", t.TypeName, t.TypeName)
		}
		return prefix + " Anonymous records have no ==: declare a named record type with `deriving (Eq)`, e.g. `type Point = {x: int, y: int} deriving (Eq)`, or compare the fields you care about, e.g. a.id == b.id."
	case *TRecordOpen:
		return prefix + " Anonymous records have no ==: declare a named record type with `deriving (Eq)`, e.g. `type Point = {x: int, y: int} deriving (Eq)`, or compare the fields you care about, e.g. a.id == b.id."
	case *TApp:
		if c, ok := t.Constructor.(*TCon); ok && (IsNominal(c, "std/option", "Option") || IsNominal(c, "std/result", "Result")) {
			return prefix + fmt.Sprintf(" %s has == only when its type arguments do.", c.Name)
		}
		return prefix + " deriving (Eq) is not supported on polymorphic types yet: pattern-match on the constructors instead."
	case *TCon:
		return eqTConHint(t, typeDeclSite{})
	}
	return prefix + " Compare a supported type instead (int, float, string, bool, or a type declared with `deriving (Eq)`)."
}

// DefaultFor returns the default type for a class (for numeric literal defaulting)
func (env *InstanceEnv) DefaultFor(class string) Type {
	if def, ok := env.defaults[class]; ok {
		return def
	}
	return nil // Require annotation
}

// SetDefault sets the default type for a class
func (env *InstanceEnv) SetDefault(class string, typ Type) {
	env.defaults[class] = typ
}

// GetDefault gets the default type for a class
func (env *InstanceEnv) GetDefault(class string) Type {
	return env.defaults[class]
}

// canonicalKey creates a normalized key for instance lookup
// NOTE: InstanceEnv keys are class+type (no namespace, no method). Reuse NormalizeTypeName.
func canonicalKey(className string, typ Type) string {
	// M-V1-NOMINAL-TYPE-IDENTITY: a nominal type's instance is keyed by its
	// defining module too, so a's `Row deriving (Eq)` is not b's Row's instance.
	if c, ok := typ.(*TCon); ok && c.Module != "" {
		return fmt.Sprintf("%s::%s::%s", className, c.Module, NormalizeTypeName(typ))
	}
	// Double-colon to match the rest of the system's visual convention for segments.
	return fmt.Sprintf("%s::%s", className, NormalizeTypeName(typ))
}

// deriveEqFromOrd creates an Eq instance from an Ord instance
// Uses the lawful definition: eq(x,y) = ¬lt(x,y) ∧ ¬lt(y,x)
func deriveEqFromOrd(ord *ClassInstance) *ClassInstance {
	// Create a derived Eq instance using Ord's methods
	return &ClassInstance{
		ClassName: "Eq",
		TypeHead:  ord.TypeHead,
		Dict: Dict{
			"eq":  fmt.Sprintf("derived_eq_from_ord_%s", NormalizeTypeName(ord.TypeHead)),
			"neq": fmt.Sprintf("derived_neq_from_ord_%s", NormalizeTypeName(ord.TypeHead)),
		},
	}
}

// AddDerivedEqForADT registers an Eq instance for an ADT type with `deriving (Eq)`.
// M-DX19: This enables the type checker to resolve Eq constraints for the ADT type.
//
// module is the ADT's defining module (M-V1-NOMINAL-TYPE-IDENTITY).
func (env *InstanceEnv) AddDerivedEqForADT(module, typeName string) error {
	// Create a TCon type for the ADT
	adtType := &TCon{Name: typeName, Module: module}

	// Check if instance already exists
	key := canonicalKey("Eq", adtType)
	if _, exists := env.instances[key]; exists {
		return nil // Already registered, nothing to do
	}

	// Add the Eq instance
	return env.Add(&ClassInstance{
		ClassName: "Eq",
		TypeHead:  adtType,
		Dict: Dict{
			"eq":  fmt.Sprintf("derived_eq_%s", typeName),
			"neq": fmt.Sprintf("derived_neq_%s", typeName),
		},
	})
}

// MissingInstanceError represents a missing type class instance
type MissingInstanceError struct {
	Class string
	Type  Type
	Hint  string
	// leaf/leafHint name the innermost part that lacks Eq when the instance
	// was being synthesized for a container (M-EQ-DERIVE-CONTAINERS).
	leaf     Type
	leafHint string
}

func (e *MissingInstanceError) Error() string {
	msg := fmt.Sprintf("No instance for %s[%s] in scope", e.Class, e.Type)
	if e.Hint != "" {
		msg += ". " + e.Hint
	}
	return msg
}

// LoadBuiltinInstances creates the standard set of built-in instances
// These would normally come from "import std/prelude"
func LoadBuiltinInstances() *InstanceEnv {
	env := NewInstanceEnv()

	// Add all built-in instances
	for _, inst := range builtinInstances() {
		if err := env.Add(inst); err != nil {
			panic(fmt.Sprintf("Failed to add built-in instance: %v", err))
		}
	}

	// Set default types for numeric literals
	env.SetDefault("Num", TInt)
	env.SetDefault("Fractional", TFloat)

	return env
}

// builtinInstances returns all built-in type class instances
func builtinInstances() []*ClassInstance {
	return []*ClassInstance{
		// Num[Int]
		{
			ClassName: "Num",
			TypeHead:  TInt,
			Dict: Dict{
				"add": "builtin_num_int_add",
				"sub": "builtin_num_int_sub",
				"mul": "builtin_num_int_mul",
				"div": "builtin_num_int_div",
			},
		},

		// Num[Float]
		{
			ClassName: "Num",
			TypeHead:  TFloat,
			Dict: Dict{
				"add": "builtin_num_float_add",
				"sub": "builtin_num_float_sub",
				"mul": "builtin_num_float_mul",
				"div": "builtin_num_float_div",
			},
		},

		// Eq[Int]
		{
			ClassName: "Eq",
			TypeHead:  TInt,
			Dict: Dict{
				"eq":  "builtin_eq_int_eq",
				"neq": "builtin_eq_int_neq",
			},
		},

		// Eq[Float] - IEEE 754 (NaN != NaN), see FloatEq
		{
			ClassName: "Eq",
			TypeHead:  TFloat,
			Dict: Dict{
				"eq":  "builtin_eq_float_eq", // IEEE: NaN!=NaN, -0==+0
				"neq": "builtin_eq_float_neq",
			},
		},

		// Eq[String]
		{
			ClassName: "Eq",
			TypeHead:  TString,
			Dict: Dict{
				"eq":  "builtin_eq_string_eq",
				"neq": "builtin_eq_string_neq",
			},
		},

		// Eq[Bool]
		{
			ClassName: "Eq",
			TypeHead:  TBool,
			Dict: Dict{
				"eq":  "builtin_eq_bool_eq",
				"neq": "builtin_eq_bool_neq",
			},
		},

		// Ord[Int]
		{
			ClassName: "Ord",
			TypeHead:  TInt,
			Super:     []string{"Eq"},
			Dict: Dict{
				"lt":  "builtin_ord_int_lt",
				"lte": "builtin_ord_int_lte",
				"gt":  "builtin_ord_int_gt",
				"gte": "builtin_ord_int_gte",
			},
		},

		// Ord[Float] - Total order with NaN greatest
		{
			ClassName: "Ord",
			TypeHead:  TFloat,
			Super:     []string{"Eq"},
			Dict: Dict{
				"lt":  "builtin_ord_float_lt", // NaN is greatest
				"lte": "builtin_ord_float_lte",
				"gt":  "builtin_ord_float_gt",
				"gte": "builtin_ord_float_gte",
			},
		},

		// Ord[String]
		{
			ClassName: "Ord",
			TypeHead:  TString,
			Super:     []string{"Eq"},
			Dict: Dict{
				"lt":  "builtin_ord_string_lt",
				"lte": "builtin_ord_string_lte",
				"gt":  "builtin_ord_string_gt",
				"gte": "builtin_ord_string_gte",
			},
		},

		// Show[Int]
		{
			ClassName: "Show",
			TypeHead:  TInt,
			Dict: Dict{
				"show": "builtin_show_int",
			},
		},

		// Show[Float]
		{
			ClassName: "Show",
			TypeHead:  TFloat,
			Dict: Dict{
				"show": "builtin_show_float",
			},
		},

		// Show[String]
		{
			ClassName: "Show",
			TypeHead:  TString,
			Dict: Dict{
				"show": "builtin_show_string",
			},
		},

		// Show[Bool]
		{
			ClassName: "Show",
			TypeHead:  TBool,
			Dict: Dict{
				"show": "builtin_show_bool",
			},
		},

		// Fractional[Float] - extends Num with fractional operations
		{
			ClassName: "Fractional",
			TypeHead:  TFloat,
			Dict: Dict{
				"divide":       "builtin_fractional_float_divide",
				"recip":        "builtin_fractional_float_recip",
				"fromRational": "builtin_fractional_float_fromRational",
			},
			Super: []string{"Num"}, // Fractional extends Num
		},
	}
}

// CanonicalDictParams creates deterministically ordered dictionary parameters
func CanonicalDictParams(constraints []ClassConstraint) []DictParam {
	// Sort by: ClassName, then Type.String()
	sort.Slice(constraints, func(i, j int) bool {
		if constraints[i].Class != constraints[j].Class {
			return constraints[i].Class < constraints[j].Class
		}
		return constraints[i].Type.String() < constraints[j].Type.String()
	})

	params := make([]DictParam, len(constraints))
	for i, c := range constraints {
		params[i] = DictParam{
			Name:      fmt.Sprintf("dict_%s_%s", c.Class, typeToName(c.Type)),
			ClassName: c.Class,
			Type:      c.Type,
		}
	}
	return params
}

// typeToName converts a type to a valid identifier name
func typeToName(t Type) string {
	s := t.String()
	// Replace non-identifier characters
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "->", "_to_")
	s = strings.ReplaceAll(s, "[", "_")
	s = strings.ReplaceAll(s, "]", "")
	s = strings.ReplaceAll(s, ",", "_")
	return s
}

// DictParam represents a dictionary parameter in a qualified type
type DictParam struct {
	Name      string // e.g., "dict_Num_α"
	ClassName string // e.g., "Num"
	Type      Type   // e.g., TVar("α")
}
