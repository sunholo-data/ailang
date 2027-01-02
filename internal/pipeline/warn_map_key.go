package pipeline

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/pcoll"
	"github.com/sunholo-data/ailang/internal/types"
)

// TC_MAP_KEY_001 — non-breaking static warning for Map/Set/groupBy key types
// that internal/pcoll/key.go rejects at runtime (issue #2376, Stage 1).
//
// std/map, std/set, and std/list are all `tier: stable`, so Stage 1 does NOT
// alter their signatures or .stdlib-golden/ baselines. Instead, this pass
// inspects elaborated Core calls and CoreTI types after typechecking and emits
// a warning whenever a Map[K, V], Set[K], or std/list.groupBy key type is
// statically known to be (or contain) a non-MapKey concrete type:
// function (TFunc2), list (TList), array (TArray), map (TMap), or bytes.
//
// Valid keys matching internal/pcoll/key.go are NOT warned:
// int, string, bool, float (NaN remains a runtime check), unit (()),
// tuples, anonymous and nominal records, and ADTs (with or without deriving Eq).
// Polymorphic type variables (TVar/TVar2) and opaque external ADTs are also
// left silent to avoid false positives.

// CodeMapKey is the stable diagnostic code for invalid Map/Set key warnings.
const CodeMapKey = "TC_MAP_KEY_001"

const mapKeyCheckDepthCap = 8

// MapKeyWarning is a non-blocking warning that a Map or Set key (or groupBy
// key) has a concrete type unsupported by internal/pcoll/key.go at runtime.
type MapKeyWarning struct {
	Location ast.Pos
	Op       string // e.g. "std/map.insert", "std/set.member", "std/list.groupBy"
	KeyType  string // rendered full key type
	LeafType string // rendered offending inner type
	LeafKind string // e.g. "function", "list", "array", "map", "bytes"
}

var _ elaborate.Warning = (*MapKeyWarning)(nil)

// Position exposes the call's 1-indexed line/col.
func (w *MapKeyWarning) Position() (line, col int) {
	return w.Location.Line, w.Location.Column
}

// Code returns the stable diagnostic code.
func (w *MapKeyWarning) Code() string { return CodeMapKey }

// WarningFile names the source file containing the offending call.
func (w *MapKeyWarning) WarningFile() string { return w.Location.File }

// Suggestion is the actionable one-line fix.
func (w *MapKeyWarning) Suggestion() string {
	return fmt.Sprintf("use a supported key type (%s; float rejects NaN at runtime)", pcoll.SupportedKeyKinds)
}

// Message is the warning summary without location or fix line.
func (w *MapKeyWarning) Message() string {
	if w.LeafType != "" && w.LeafType != w.KeyType {
		return fmt.Sprintf("%s uses unsupported key type %s (contains %s %s); this fails at runtime",
			w.Op, w.KeyType, w.LeafKind, w.LeafType)
	}
	return fmt.Sprintf("%s uses unsupported key type %s (%s); this fails at runtime",
		w.Op, w.KeyType, w.LeafKind)
}

// String renders the warning for stderr.
func (w *MapKeyWarning) String() string {
	return fmt.Sprintf("%s at %s\n  %s.\n  Fix: %s",
		CodeMapKey, w.Location.String(), w.Message(), w.Suggestion())
}

type mapKeyRule struct {
	checkResult bool // extract key type from call result (Map[K, V] or Set[K])
	argIndex    int  // >= 0: extract key type directly from Args[argIndex]
	mapArgIndex int  // >= 0: extract key type from Map[K, V] or Set[K] in Args[mapArgIndex]
}

var mapKeyRules = map[core.GlobalRef]mapKeyRule{
	// std/map
	{Module: "std/map", Name: "empty"}:     {checkResult: true, argIndex: -1, mapArgIndex: -1},
	{Module: "std/map", Name: "fromList"}:  {checkResult: true, argIndex: -1, mapArgIndex: -1},
	{Module: "std/map", Name: "insert"}:    {checkResult: true, argIndex: 1, mapArgIndex: 0},
	{Module: "std/map", Name: "lookup"}:    {argIndex: 1, mapArgIndex: 0},
	{Module: "std/map", Name: "getOrElse"}: {argIndex: 1, mapArgIndex: 0},
	{Module: "std/map", Name: "member"}:    {argIndex: 1, mapArgIndex: 0},
	{Module: "std/map", Name: "remove"}:    {checkResult: true, argIndex: 1, mapArgIndex: 0},
	{Module: "std/map", Name: "update"}:    {checkResult: true, argIndex: 1, mapArgIndex: 0},
	{Module: "std/map", Name: "keys"}:      {argIndex: -1, mapArgIndex: 0},
	{Module: "std/map", Name: "toList"}:    {argIndex: -1, mapArgIndex: 0},
	{Module: "std/map", Name: "filter"}:    {checkResult: true, argIndex: -1, mapArgIndex: 1},
	{Module: "std/map", Name: "mapValues"}: {checkResult: true, argIndex: -1, mapArgIndex: 1},
	// std/set
	{Module: "std/set", Name: "empty"}:      {checkResult: true, argIndex: -1, mapArgIndex: -1},
	{Module: "std/set", Name: "fromList"}:   {checkResult: true, argIndex: -1, mapArgIndex: -1},
	{Module: "std/set", Name: "insert"}:     {checkResult: true, argIndex: 1, mapArgIndex: 0},
	{Module: "std/set", Name: "remove"}:     {checkResult: true, argIndex: 1, mapArgIndex: 0},
	{Module: "std/set", Name: "member"}:     {argIndex: 1, mapArgIndex: 0},
	{Module: "std/set", Name: "toList"}:     {argIndex: -1, mapArgIndex: 0},
	{Module: "std/set", Name: "union"}:      {checkResult: true, argIndex: -1, mapArgIndex: 0},
	{Module: "std/set", Name: "intersect"}:  {checkResult: true, argIndex: -1, mapArgIndex: 0},
	{Module: "std/set", Name: "difference"}: {checkResult: true, argIndex: -1, mapArgIndex: 0},
	// std/list
	{Module: "std/list", Name: "groupBy"}: {checkResult: true, argIndex: -1, mapArgIndex: -1},
}

// DetectMapKeyWarnings inspects a CompileUnit's Core expressions and CoreTI
// types and returns non-blocking TC_MAP_KEY_001 warnings for unsupported Map,
// Set, and groupBy key types.
func DetectMapKeyWarnings(unit *CompileUnit) []elaborate.Warning {
	if unit == nil || unit.Core == nil || unit.CoreTI == nil {
		return nil
	}
	// Never warn on stdlib implementation modules themselves (polymorphic).
	if unit.ID == "std/map" || unit.ID == "std/set" || unit.ID == "std/list" {
		return nil
	}
	return detectMapKeyWarningsInCore(unit.Core, unit.CoreTI, unit.Constructors)
}

func detectMapKeyWarningsInCore(prog *core.Program, coreTI types.CoreTypeInfo, ctors map[string]*ConstructorInfo) []elaborate.Warning {
	if prog == nil || coreTI == nil {
		return nil
	}
	adtDefs := groupConstructorsByType(ctors)
	var out []elaborate.Warning
	seen := map[string]bool{}

	checkKey := func(loc ast.Pos, op string, keyType types.Type) {
		if keyType == nil {
			return
		}
		leaf, kind, bad := findInvalidMapKeyPart(keyType, adtDefs, nil, 0)
		if !bad {
			return
		}
		keyStr := keyType.String()
		dedup := fmt.Sprintf("%s:%d:%d:%s:%s", loc.File, loc.Line, loc.Column, op, keyStr)
		if seen[dedup] {
			return
		}
		seen[dedup] = true
		leafStr := ""
		if leaf != nil {
			leafStr = leaf.String()
		}
		out = append(out, &MapKeyWarning{
			Location: loc,
			Op:       op,
			KeyType:  keyStr,
			LeafType: leafStr,
			LeafKind: kind,
		})
	}

	var visit func(e core.CoreExpr)
	visit = func(e core.CoreExpr) {
		switch n := e.(type) {
		case *core.App:
			if vg, ok := n.Func.(*core.VarGlobal); ok {
				if rule, ok := mapKeyRules[vg.Ref]; ok {
					loc := n.OriginalSpan()
					if loc.Line == 0 && n.Func != nil {
						loc = n.Func.OriginalSpan()
					}
					op := vg.Ref.Module + "." + vg.Ref.Name
					// Prefer explicit key argument, then map/set argument, then result type.
					checked := false
					if rule.argIndex >= 0 && rule.argIndex < len(n.Args) {
						if argT, ok := coreTI.GetForExpr(n.Args[rule.argIndex]); ok {
							checkKey(loc, op, argT)
							checked = true
						}
					}
					if !checked && rule.mapArgIndex >= 0 && rule.mapArgIndex < len(n.Args) {
						if argT, ok := coreTI.GetForExpr(n.Args[rule.mapArgIndex]); ok {
							if k := extractMapOrSetKey(argT); k != nil {
								checkKey(loc, op, k)
								checked = true
							}
						}
					}
					if !checked && rule.checkResult {
						if resT, ok := coreTI.GetForExpr(n); ok {
							if k := extractMapOrSetKey(resT); k != nil {
								checkKey(loc, op, k)
							}
						}
					}
				}
			}
		case *core.Tuple:
			for _, el := range n.Elements {
				walkCore(el, visit)
			}
		case *core.Array:
			for _, el := range n.Elements {
				walkCore(el, visit)
			}
		case *core.RecordUpdate:
			walkCore(n.Base, visit)
			for _, v := range n.Updates {
				walkCore(v, visit)
			}
		}
	}
	WalkCore(prog, visit)
	// Suppress redundant std/map.empty / std/set.empty warnings when a
	// non-empty operation on the same line already flags the exact same key type.
	nonEmptyOnLine := map[string]bool{}
	for _, w := range out {
		mw := w.(*MapKeyWarning)
		if mw.Op != "std/map.empty" && mw.Op != "std/set.empty" {
			nonEmptyOnLine[fmt.Sprintf("%s:%d:%s", mw.Location.File, mw.Location.Line, mw.KeyType)] = true
		}
	}
	if len(nonEmptyOnLine) == 0 {
		return out
	}
	filtered := out[:0]
	for _, w := range out {
		mw := w.(*MapKeyWarning)
		if (mw.Op == "std/map.empty" || mw.Op == "std/set.empty") &&
			nonEmptyOnLine[fmt.Sprintf("%s:%d:%s", mw.Location.File, mw.Location.Line, mw.KeyType)] {
			continue
		}
		filtered = append(filtered, w)
	}
	return filtered
}

func groupConstructorsByType(ctors map[string]*ConstructorInfo) map[string][]*ConstructorInfo {
	if len(ctors) == 0 {
		return nil
	}
	out := map[string][]*ConstructorInfo{}
	for _, info := range ctors {
		if info == nil || info.TypeName == "" {
			continue
		}
		out[info.TypeName] = append(out[info.TypeName], info)
	}
	for name := range out {
		sort.Slice(out[name], func(i, j int) bool {
			return out[name][i].CtorName < out[name][j].CtorName
		})
	}
	return out
}

func extractMapOrSetKey(t types.Type) types.Type {
	switch tt := t.(type) {
	case *types.TMap:
		return tt.Key
	case *types.TApp:
		con, ok := tt.Constructor.(*types.TCon)
		if !ok {
			return nil
		}
		switch {
		case con.Name == "Map" && len(tt.Args) == 2:
			return tt.Args[0]
		case con.Name == "Set" && len(tt.Args) == 1:
			return tt.Args[0]
		}
	}
	return nil
}

// findInvalidMapKeyPart mirrors internal/pcoll/key.go's key grammar.
// It returns (leaf, kind, true) only when t is statically known to be or
// contain a concrete type rejected by pcoll.KeyWriter (function, list, array,
// map, bytes). Polymorphic variables and unknown external ADTs return false.
func findInvalidMapKeyPart(t types.Type, adtDefs map[string][]*ConstructorInfo, expanding []types.Type, depth int) (types.Type, string, bool) {
	if t == nil || depth > mapKeyCheckDepthCap {
		return nil, "", false
	}
	switch tt := t.(type) {
	case *types.TVar, *types.TVar2:
		return nil, "", false
	case *types.TFunc2:
		return tt, "function", true
	case *types.TList:
		return tt, "list", true
	case *types.TArray:
		return tt, "array", true
	case *types.TMap:
		return tt, "map", true
	case *types.TCon:
		switch tt.Name {
		case "int", "string", "bool", "float", "()", "unit":
			return nil, "", false
		case "bytes", "Bytes":
			return tt, "bytes", true
		case "Set":
			return tt, "map", true
		}
		// Local ADT with nullary/non-parameterized constructors.
		if defs, ok := adtDefs[tt.Name]; ok {
			return checkADTKeyFields(tt, defs, nil, adtDefs, expanding, depth)
		}
		return nil, "", false
	case *types.TTuple:
		for _, el := range tt.Elements {
			if leaf, kind, bad := findInvalidMapKeyPart(el, adtDefs, expanding, depth+1); bad {
				return leaf, kind, true
			}
		}
		return nil, "", false
	case *types.TRecord:
		// Sort field names for deterministic diagnostics.
		names := make([]string, 0, len(tt.Fields))
		for name := range tt.Fields {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if leaf, kind, bad := findInvalidMapKeyPart(tt.Fields[name], adtDefs, expanding, depth+1); bad {
				return leaf, kind, true
			}
		}
		return nil, "", false
	case *types.TRecordOpen:
		names := make([]string, 0, len(tt.Fields))
		for name := range tt.Fields {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if leaf, kind, bad := findInvalidMapKeyPart(tt.Fields[name], adtDefs, expanding, depth+1); bad {
				return leaf, kind, true
			}
		}
		return nil, "", false
	case *types.TApp:
		con, ok := tt.Constructor.(*types.TCon)
		if !ok {
			return nil, "", false
		}
		switch {
		case con.Name == "list" || con.Name == "List":
			return tt, "list", true
		case con.Name == "Array":
			return tt, "array", true
		case con.Name == "Map":
			return tt, "map", true
		case con.Name == "bytes" || con.Name == "Bytes":
			return tt, "bytes", true
		case con.Name == "Set" && (con.Module == "" || con.Module == "std/set"):
			// std/set.Set[a] is defined as Set(Map[a, ()]), so it wraps a Map.
			return tt, "map", true
		case (con.Name == "Option" && len(tt.Args) == 1 && (con.Module == "" || con.Module == "std/option")) ||
			(con.Name == "Result" && len(tt.Args) == 2 && (con.Module == "" || con.Module == "std/result")):
			for _, arg := range tt.Args {
				if leaf, kind, bad := findInvalidMapKeyPart(arg, adtDefs, expanding, depth+1); bad {
					return leaf, kind, true
				}
			}
			return nil, "", false
		}
		if defs, ok := adtDefs[con.Name]; ok {
			return checkADTKeyFields(tt, defs, tt.Args, adtDefs, expanding, depth)
		}
		return nil, "", false
	}
	return nil, "", false
}

func checkADTKeyFields(typ types.Type, defs []*ConstructorInfo, args []types.Type, adtDefs map[string][]*ConstructorInfo, expanding []types.Type, depth int) (types.Type, string, bool) {
	// A repeated constructor name alone is not a cycle. Box[Box[K]] must
	// descend into Box[K] to check K. Compare the full instantiation on
	// this path, retaining the depth cap for recursion that changes arguments.
	for _, parent := range expanding {
		if types.SafeEquals(parent, typ) {
			return nil, "", false
		}
	}
	expanding = append(expanding, typ)

	for _, info := range defs {
		subs := map[string]types.Type{}
		for i, paramName := range info.TypeParamNames {
			if i < len(args) {
				subs[paramName] = args[i]
			}
		}
		for _, ft := range info.InternalFieldTypes {
			if ft == nil {
				continue
			}
			if len(subs) > 0 {
				ft = ft.Substitute(subs)
			}
			if leaf, kind, bad := findInvalidMapKeyPart(ft, adtDefs, expanding, depth+1); bad {
				return leaf, kind, true
			}
		}
	}
	return nil, "", false
}

// isSupportedMapKeyType is a convenience predicate used by tests; matches
// findInvalidMapKeyPart so there is a single source of truth.
func isSupportedMapKeyType(t types.Type, adtDefs map[string][]*ConstructorInfo) bool {
	_, _, bad := findInvalidMapKeyPart(t, adtDefs, nil, 0)
	return !bad
}
