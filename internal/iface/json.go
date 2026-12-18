package iface

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/types"
)

// InterfaceJSON represents the normalized JSON format for module interfaces
type InterfaceJSON struct {
	Module string     `json:"module"`
	Types  []TypeJSON `json:"types"`
	Funcs  []FuncJSON `json:"funcs"`
	Schema string     `json:"schema"`
}

// TypeJSON represents an exported type in normalized form
type TypeJSON struct {
	Name   string   `json:"name"`
	Params []string `json:"params,omitempty"`
	Ctors  []string `json:"ctors,omitempty"`
	// Alias is the rendered underlying structure of a type alias — chiefly record types
	// (`{label: type, ...}`). M-IFACE-RECORD-FIELDS: without this, `type TableCell = {...}`
	// rendered as a bare `type TableCell`, so an agent couldn't build/destructure the record
	// from the compact iface and fell back to cat-ing the full source.
	Alias string `json:"alias,omitempty"`
	// Tier is the module's default tier (stable|experimental|internal) from
	// std/STABILITY.toml: present on every std type, omitted outside std.
	Tier string `json:"tier,omitempty"`
}

// FuncJSON represents an exported function in normalized form
type FuncJSON struct {
	IFC  *types.ImportedIFCSig `json:"ifc,omitempty"`
	Name string                `json:"name"`
	Type string                `json:"type"`
	// TypeRows is Type with every effect row's variable printed, callbacks
	// included: mapE's `((a)->b!{c},list[a])->list[b]!{c}` where Type reads
	// `((a)->b,list[a])->list[b]`. Present only when it differs from Type.
	// Interface hashing ignores it (HashProjection clears it), so recording it
	// moves no package identity; the stable-surface gate compares it.
	TypeRows string `json:"type_rows,omitempty"`
	// Constraints are the export's class constraints (#2290), e.g. "Ord[a]",
	// with the same canonical variable names as Type. Omitted when none.
	Constraints []string `json:"constraints,omitempty"`
	// Literals are the type variables (named as in Type) whose Num constraint
	// carries an integer literal (#2378): the export is compiled once per
	// numeric instance of them, and an importer names those variants from
	// this. Omitted when none (a literal-free generic has one body for all).
	Literals []string `json:"literals,omitempty"`
	Effects  []string `json:"effects"`
	Pure     bool     `json:"pure"`
	// Tier (M-V1-STDLIB-SURFACE-POLISH §6.1): the module default, or
	// "experimental" for an @experimental function. Present on every std
	// function; outside std only when @experimental sets it.
	Tier string `json:"tier,omitempty"`
	// ReplacedBy and DeprecationNote mirror @deprecated("replacement", "note").
	// Deprecation is not a tier: a deprecated Stable function stays stable.
	ReplacedBy      string `json:"replaced_by,omitempty"`
	DeprecationNote string `json:"deprecation_note,omitempty"`
	// Contracts: normalised requires/ensures (M-PKG-PARALLEL-AGENTS D7). In the
	// v2 signature set; stripped by HashProjection, so not in interface_hash_v2.
	Contracts []string `json:"contracts,omitempty"`
}

// ToNormalizedJSON converts an Iface to normalized JSON
// Normalization rules:
// - Sort all arrays alphabetically
// - Canonicalize type variables to a, b, c, ...
// - Sort effect rows alphabetically
// - Deterministic field ordering (via struct tags)
func (i *Iface) ToNormalizedJSON() ([]byte, error) {
	if i.Schema == SchemaVersion {
		if err := i.ValidateIFC(); err != nil {
			return nil, err
		}
	}
	// A facade renders its re-exports as if it declared them
	// (M-PKG-PARALLEL-AGENTS C1), so a moved module keeps its signature lines.
	i = i.withReexports()
	result := InterfaceJSON{
		Module: i.Module,
		Schema: i.Schema,
		Types:  make([]TypeJSON, 0),
		Funcs:  make([]FuncJSON, 0),
	}

	// Build types map (type name -> rendered constructor signatures).
	// M-IFACE-COMPACT-ADT-FIELDS: each entry is the full "Name({fields})" / "Name(t1, t2)"
	// signature (not just the bare name) so the compact iface is usable for ADT construction.
	typeToCtors := make(map[string][]string)
	for ctorName, ctor := range i.Constructors {
		typeToCtors[ctor.TypeName] = append(typeToCtors[ctor.TypeName], renderConstructor(ctorName, ctor.FieldTypes))
	}

	// Sort constructors within each type
	for typeName := range typeToCtors {
		sort.Strings(typeToCtors[typeName])
	}

	// Add types (sorted by name)
	typeNames := make([]string, 0, len(i.Types))
	for name := range i.Types {
		typeNames = append(typeNames, name)
	}
	sort.Strings(typeNames)

	for _, name := range typeNames {
		typeExport := i.Types[name]

		// Generate canonical type parameters (a, b, c, ...)
		params := make([]string, typeExport.Arity)
		for j := 0; j < typeExport.Arity; j++ {
			params[j] = string(rune('a' + j))
		}

		typeJSON := TypeJSON{
			Name:   name,
			Params: params,
			Ctors:  typeToCtors[name], // Already sorted
			Tier:   i.Tier,
		}

		// M-IFACE-RECORD-FIELDS: a record/type alias has no constructors; render its underlying
		// structure (e.g. `{text: string, colSpan: int, ...}`) so the iface shows the fields.
		if alias, ok := i.TypeAliases[name]; ok && len(typeJSON.Ctors) == 0 {
			typeJSON.Alias = renderTypeAlias(alias)
		}

		result.Types = append(result.Types, typeJSON)
	}

	// Add functions (sorted by name)
	funcNames := make([]string, 0, len(i.Exports))
	for name := range i.Exports {
		funcNames = append(funcNames, name)
	}
	sort.Strings(funcNames)

	for _, name := range funcNames {
		export := i.Exports[name]

		// Format type with canonicalized variables
		typeStr, constraints, literals := canonicalizeSchemeParts(export.Type)

		// Extract and sort effects
		effects := extractEffects(export.Type)

		typeRows := canonicalizeSchemeRows(export.Type)
		if typeRows == typeStr {
			typeRows = ""
		}

		funcJSON := FuncJSON{
			IFC:             export.IFC,
			Name:            name,
			Type:            typeStr,
			TypeRows:        typeRows,
			Constraints:     constraints,
			Literals:        literals,
			Effects:         effects,
			Pure:            export.Purity,
			Tier:            export.Tier,
			ReplacedBy:      export.ReplacedBy,
			DeprecationNote: export.DeprecationNote,
			Contracts:       export.Contracts,
		}

		result.Funcs = append(result.Funcs, funcJSON)
	}

	// Use deterministic JSON encoding
	return json.MarshalIndent(result, "", "  ")
}

// renderConstructor renders an ADT constructor as "Name" (nullary) or "Name(f1, f2, ...)"
// with canonical type-variable names, so the compact interface shows how to build each
// variant (e.g. HeadingBlock({text: string, level: int})). M-IFACE-COMPACT-ADT-FIELDS.
func renderConstructor(name string, fieldTypes []types.Type) string {
	if len(fieldTypes) == 0 {
		return name
	}
	varMap := make(map[string]string)
	varCounter := 0
	getCanonName := func(original string) string {
		if canon, ok := varMap[original]; ok {
			return canon
		}
		canon := string(rune('a' + varCounter))
		varMap[original] = canon
		varCounter++
		return canon
	}
	parts := make([]string, len(fieldTypes))
	for i, ft := range fieldTypes {
		parts[i] = formatTypeCanonical(ft, getCanonName)
	}
	return name + "(" + strings.Join(parts, ", ") + ")"
}

// renderTypeAlias renders a type alias's underlying structure (chiefly a record `{text: string,
// colSpan: int, ...}`) with canonical type-variable names, so the compact iface exposes record
// fields instead of a bare `type Name`. M-IFACE-RECORD-FIELDS.
func renderTypeAlias(target types.Type) string {
	// M-ALIAS-BODY-CLOSURE tags a closed record alias with its own name (the nominal
	// rule unification relies on). The alias BODY is the structure, though: rendering
	// the root by TypeName would print `Foo = Foo`. Strip the tag on the root only;
	// nested aliases inside the body still render by name, as before closure.
	if rec, ok := target.(*types.TRecord); ok && rec.TypeName != "" {
		structural := *rec
		structural.TypeName = ""
		target = &structural
	}
	varMap := make(map[string]string)
	varCounter := 0
	getCanonName := func(original string) string {
		if canon, ok := varMap[original]; ok {
			return canon
		}
		canon := string(rune('a' + varCounter))
		varMap[original] = canon
		varCounter++
		return canon
	}
	return formatTypeCanonical(target, getCanonName)
}

// canonicalizeSchemeParts renders a scheme's type, with its type variables
// renamed a, b, c, … in order of appearance, and its class constraints with
// the same naming, so "Ord[a]" names the a of the type (it replaces
// canonicalizeType, which rendered the type alone). Constraints are sorted and
// de-duplicated. The third result names the variables of Literal Num
// constraints (#2378), sorted.
func canonicalizeSchemeParts(scheme *types.Scheme) (string, []string, []string) {
	if scheme == nil || scheme.Type == nil {
		return "unknown", nil, nil
	}
	varMap := make(map[string]string)
	varCounter := 0
	getCanonName := func(original string) string {
		if canon, ok := varMap[original]; ok {
			return canon
		}
		canon := string(rune('a' + varCounter))
		varMap[original] = canon
		varCounter++
		return canon
	}
	typeStr := formatTypeCanonical(scheme.Type, getCanonName)
	if len(scheme.Constraints) == 0 {
		return typeStr, nil, nil
	}
	var literals []string
	for _, c := range scheme.Constraints {
		if c.Literal && c.Class == "Num" {
			if v := formatTypeCanonical(c.Type, getCanonName); !slices.Contains(literals, v) {
				literals = append(literals, v)
			}
		}
	}
	sort.Strings(literals)
	seen := make(map[string]bool, len(scheme.Constraints))
	out := make([]string, 0, len(scheme.Constraints))
	for _, c := range scheme.Constraints {
		r := c.Class + "[" + formatTypeCanonical(c.Type, getCanonName) + "]"
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return typeStr, out, literals
}

// maxTypeRenderDepth bounds formatTypeCanonical recursion so a cyclic types.Type
// (e.g. a self-referential record produced during inference) can never hang the
// renderer. See .claude/rules/type-system.md "Safe Type Traversal".
const maxTypeRenderDepth = 32

// formatTypeCanonical formats a type with canonical variable names.
func formatTypeCanonical(t types.Type, getCanonName func(string) string) string {
	return formatTypeCanonicalDepth(t, getCanonName, 0, false)
}

// canonicalizeSchemeRows renders a scheme's type like canonicalizeSchemeParts,
// but with every effect row's variable printed (`!{e}`, `!{IO|e}`), callbacks
// included. It feeds FuncJSON.TypeRows, which interface hashing ignores: the
// hashed `type` string must stay byte-identical across releases (PUB005), so
// effect-row variables are recorded beside it, never inside it.
func canonicalizeSchemeRows(scheme *types.Scheme) string {
	if scheme == nil || scheme.Type == nil {
		return ""
	}
	varMap := make(map[string]string)
	getCanonName := func(original string) string {
		if canon, ok := varMap[original]; ok {
			return canon
		}
		canon := string(rune('a' + len(varMap)))
		varMap[original] = canon
		return canon
	}
	return formatTypeCanonicalDepth(scheme.Type, getCanonName, 0, true)
}

// formatTypeCanonicalDepth is the cycle-safe worker for formatTypeCanonical.
func formatTypeCanonicalDepth(t types.Type, getCanonName func(string) string, depth int, rows bool) string {
	if depth > maxTypeRenderDepth {
		return "_" // cycle / over-deep guard
	}
	switch typ := t.(type) {
	case *types.TVar2:
		return getCanonName(typ.Name)
	case *types.TFunc2:
		// Format: (param1, param2, ...) -> result [! {effects}]
		params := make([]string, len(typ.Params))
		for i, p := range typ.Params {
			params[i] = formatTypeCanonicalDepth(p, getCanonName, depth+1, rows)
		}

		result := "(" + joinTypes(params) + ")->" + formatTypeCanonicalDepth(typ.Return, getCanonName, depth+1, rows)

		// Add effects if present. The hashed `type` form prints labels only; the
		// `type_rows` form (rows) also prints an open row's variable, so a
		// callback's `! {e}` and the export's own `! {e}` are visible.
		var tail string
		if rows && typ.EffectRow != nil && typ.EffectRow.Tail != nil {
			tail = getCanonName(typ.EffectRow.Tail.Name)
		}
		if typ.EffectRow != nil && (len(typ.EffectRow.Labels) > 0 || tail != "") {
			effectNames := make([]string, 0, len(typ.EffectRow.Labels))
			for name := range typ.EffectRow.Labels {
				effectNames = append(effectNames, name)
			}
			sort.Strings(effectNames)
			body := joinTypes(effectNames)
			if tail != "" {
				if body != "" {
					body += "|"
				}
				body += tail
			}
			result += "!{" + body + "}"
		} else if typ.EffectRow != nil && typ.EffectRow.Tail == nil && typ.ConcreteEffectContract {
			result += "!{}"
		}

		return result
	case *types.TList:
		return "[" + formatTypeCanonicalDepth(typ.Element, getCanonName, depth+1, rows) + "]"
	case *types.TCon:
		return typ.Name
	case *types.TApp:
		// Handle type applications like List[a], Option[b]
		// Format constructor and arguments shallowly to avoid cyclic type issues
		args := make([]string, len(typ.Args))
		for i, arg := range typ.Args {
			args[i] = formatTypeCanonicalDepth(arg, getCanonName, depth+1, rows)
		}
		return formatTypeCanonicalDepth(typ.Constructor, getCanonName, depth+1, rows) + "[" + joinTypes(args) + "]"
	case *types.TRecord:
		// M-IFACE-COMPACT-ADT-FIELDS: render records structurally ({label: type, ...})
		// so the compact interface is usable for ADT construction, instead of leaking
		// the Go internal "<*types.TRecord>". A nominal record (unified with a named
		// type) renders as that name so the consumer can look it up.
		if typ.TypeName != "" {
			return typ.TypeName
		}
		// Merge explicit Fields with any labels carried on the row. A closed record
		// has no row tail and renders without "..."; an open (row-polymorphic) record
		// renders "...<rowvar>".
		merged := make(map[string]types.Type, len(typ.Fields))
		for name, ft := range typ.Fields {
			merged[name] = ft
		}
		openTail := mergeRecordRow(merged, typ.Row, getCanonName, depth, rows)
		return formatRecordCanonical(merged, openTail, getCanonName, depth, rows)
	case *types.TRecord2:
		// #1374: the row-based record (e.g. std/ai's AIError inside Result[...])
		// renders exactly like TRecord: sorted labels, "...<rowvar>" when open.
		if typ.Row == nil {
			return "{}"
		}
		openTail := ""
		if typ.Row.Tail != nil {
			openTail = "..." + getCanonName(typ.Row.Tail.Name)
		}
		return formatRecordCanonical(typ.Row.Labels, openTail, getCanonName, depth, rows)
	case *types.TRecordOpen:
		// Field-access shim record ({x: a | r}); same rendering as an open TRecord.
		// Its row can be a concrete *types.Row (a duplicate label not yet
		// unified, #2288 review): it renders structurally, never as `<*types.Row>`,
		// which interface_hash v2 would hash as the same string for any row.
		merged := make(map[string]types.Type, len(typ.Fields))
		for name, ft := range typ.Fields {
			merged[name] = ft
		}
		openTail := mergeRecordRow(merged, typ.Row, getCanonName, depth, rows)
		return formatRecordCanonical(merged, openTail, getCanonName, depth, rows)
	case *types.TTuple:
		elems := make([]string, len(typ.Elements))
		for i, e := range typ.Elements {
			elems[i] = formatTypeCanonicalDepth(e, getCanonName, depth+1, rows)
		}
		return "(" + joinTypes(elems) + ")"
	case *types.TArray:
		return "Array[" + formatTypeCanonicalDepth(typ.Element, getCanonName, depth+1, rows) + "]"
	case *types.TMap:
		return "Map[" + formatTypeCanonicalDepth(typ.Key, getCanonName, depth+1, rows) + "," +
			formatTypeCanonicalDepth(typ.Value, getCanonName, depth+1, rows) + "]"
	case *types.TLabelled:
		// IFC-labelled type: the inner type plus its label, as the checker prints it
		// (string<secret>); a bottom label carries no information and is dropped.
		inner := formatTypeCanonicalDepth(typ.Inner, getCanonName, depth+1, rows)
		if typ.L == nil || typ.L == types.LabelBottom() {
			return inner
		}
		return inner + "<" + strings.TrimSuffix(strings.TrimPrefix(typ.L.String(), "<"), ">") + ">"
	case *types.TVar:
		return getCanonName(typ.Name)
	case *types.RowVar:
		return getCanonName(typ.Name)
	default:
		// Fallback: return type name without traversing (cycle-safe)
		// Don't call t.String() as it may hang on cyclic types
		return fmt.Sprintf("<%T>", t)
	}
}

// formatRecordCanonical renders record fields as {label: type, ...} in label
// order, followed by openTail ("...<rowvar>") when the record is open.
func formatRecordCanonical(fields map[string]types.Type, openTail string, getCanonName func(string) string, depth int, rows bool) string {
	labels := make([]string, 0, len(fields))
	for name := range fields {
		labels = append(labels, name)
	}
	sort.Strings(labels)
	parts := make([]string, 0, len(labels)+1)
	for _, name := range labels {
		parts = append(parts, name+": "+formatTypeCanonicalDepth(fields[name], getCanonName, depth+1, rows))
	}
	if openTail != "" {
		parts = append(parts, openTail)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// joinTypes joins type strings with commas
func joinTypes(strs []string) string {
	result := ""
	for i, s := range strs {
		if i > 0 {
			result += ","
		}
		result += s
	}
	return result
}

// extractEffects extracts and sorts effect names from a Scheme
func extractEffects(scheme *types.Scheme) []string {
	if scheme == nil || scheme.Type == nil {
		return []string{}
	}

	// Extract from TFunc2 effect row
	if funcType, ok := scheme.Type.(*types.TFunc2); ok {
		if funcType.EffectRow != nil && len(funcType.EffectRow.Labels) > 0 {
			effects := make([]string, 0, len(funcType.EffectRow.Labels))
			for name := range funcType.EffectRow.Labels {
				effects = append(effects, name)
			}
			sort.Strings(effects)
			return effects
		}
	}

	return []string{}
}

// mergeRecordRow adds a record row's labels to merged (the record's own fields
// win, as in the checker's recordShape.extend) and returns the "...<rowvar>"
// suffix, empty for a closed record.
func mergeRecordRow(merged map[string]types.Type, row types.Type, getCanonName func(string) string, depth int, rows bool) string {
	switch r := row.(type) {
	case nil:
		return ""
	case *types.Row:
		for name, ft := range r.Labels {
			if _, has := merged[name]; !has {
				merged[name] = ft
			}
		}
		if r.Tail != nil {
			return "..." + getCanonName(r.Tail.Name)
		}
		return ""
	default:
		return "..." + formatTypeCanonicalDepth(row, getCanonName, depth+1, rows)
	}
}
