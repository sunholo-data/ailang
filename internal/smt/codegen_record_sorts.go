package smt

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// activeASTTypeAliases holds nullary `type Q = P` AST aliases for the current
// Verify pass so checked node types naming `Q` resolve to `P`'s SMT record sort.
var activeASTTypeAliases map[string]ast.Type

func resolveASTAliasSortName(name string) string {
	if name == "" {
		return ""
	}
	if activeRecordTypes != nil {
		if _, ok := activeRecordTypes[name]; ok {
			return name
		}
	}
	if len(activeASTTypeAliases) == 0 {
		return name
	}
	cur := name
	for range 16 {
		next, ok := activeASTTypeAliases[cur]
		if !ok {
			break
		}
		st, ok := next.(*ast.SimpleType)
		if !ok || st.Name == "" || st.Name == cur {
			break
		}
		cur = st.Name
		if activeRecordTypes != nil {
			if _, ok := activeRecordTypes[cur]; ok {
				return cur
			}
		}
	}
	return cur
}

// beginRecordSorts makes every record sort this function's script will
// declare findable by its field set, and returns the alias declarations still
// to be emitted. It runs BEFORE callee resolution: helper bodies are encoded
// there, and a record literal in a helper (std/json's kv builds
// {key, value}) needs the sort as much as one in the verified body does.
//
// Two sources, in priority order: named record aliases (type TableCell =
// {...}), then the inline records of ADT constructor fields
// (ExtraDeclarations, e.g. Json's Record_key_value). Those are emitted by the
// ADT pass with their ADT; here they are only registered.
func beginRecordSorts(opts []EncodeFunctionOpts) ([]pendingDecl, func(), error) {
	activeRecordTypes = make(map[string]*RecordTypeInfo)
	activeFieldSetToSort = make(map[string]string)
	activeVarSorts = make(map[string]string)
	done := func() {
		activeRecordTypes = nil
		activeFieldSetToSort = nil
		activeVarSorts = nil
	}
	if len(opts) == 0 {
		return nil, done, nil
	}
	var aliasDecls []pendingDecl
	aliasNames := make([]string, 0, len(opts[0].RecordTypeAliases))
	for name := range opts[0].RecordTypeAliases {
		aliasNames = append(aliasNames, name)
	}
	sort.Strings(aliasNames)
	for _, aliasName := range aliasNames {
		rec := opts[0].RecordTypeAliases[aliasName]
		fieldSorts, err := MapRecordFields(&types.TRecord{Fields: rec.Fields, TypeName: aliasName})
		if err != nil {
			done()
			return nil, func() {}, fmt.Errorf("%w: record alias %q: %v", ErrUnresolvableTypes, aliasName, err)
		}
		registerRecordAlias(aliasName, fieldSorts)
		aliasDecls = append(aliasDecls, pendingDecl{sortName: aliasName, decl: DeclareRecordDatatype(aliasName, fieldSorts)})
	}
	for _, decl := range opts[0].ExtraDeclarations {
		if info := recordInfoFromDecl(decl); info != nil {
			registerRecordSort(info)
		}
	}
	return aliasDecls, done, nil
}

// recordCandidatesForFieldNames returns every active record sort whose exact
// sorted field-name slice equals names, in deterministic order: the primary
// owner in activeFieldSetToSort first (when present), followed by any other
// matching sorts ordered by SortName.
func recordCandidatesForFieldNames(names []string) []*RecordTypeInfo {
	if activeRecordTypes == nil {
		return nil
	}
	primaryName := ""
	if activeFieldSetToSort != nil {
		primaryName = activeFieldSetToSort[strings.Join(names, ",")]
	}
	var primary *RecordTypeInfo
	var rest []*RecordTypeInfo
	for _, info := range activeRecordTypes {
		if info == nil || !slices.Equal(info.FieldNames, names) {
			continue
		}
		if info.SortName == primaryName && primary == nil {
			primary = info
		} else {
			rest = append(rest, info)
		}
	}
	sort.Slice(rest, func(i, j int) bool {
		return rest[i].SortName < rest[j].SortName
	})
	if primary != nil {
		return append([]*RecordTypeInfo{primary}, rest...)
	}
	return rest
}

// checkedRecordSortName returns the nominal record sort name carried on expr's
// elaborated type, or "" when expr has no nominal record type.
func checkedRecordSortName(expr core.CoreExpr) string {
	switch t := hofExprType(expr).(type) {
	case *types.TRecord:
		if t.TypeName != "" {
			return resolveASTAliasSortName(t.TypeName)
		}
	case *types.TCon:
		if t.Name != "" && !isPrimitiveTypeName(t.Name) {
			return resolveASTAliasSortName(t.Name)
		}
	}
	return ""
}

// checkedHintSort returns expr's checked SMT sort when it is a declared record
// or sequence sort worth propagating into if/match branches.
func checkedHintSort(expr core.CoreExpr) string {
	s := checkedNonAnonSort(expr)
	if s == "" {
		return ""
	}
	if activeRecordTypes != nil && activeRecordTypes[s] != nil {
		return s
	}
	if _, isSeq := seqElemSort(s); isSeq {
		return s
	}
	return ""
}

// checkedNonAnonSort returns expr's checked SMT sort except when expr is an
// untyped anonymous record (`Record_...`) not itself registered as a sort.
func checkedNonAnonSort(expr core.CoreExpr) string {
	s := checkedSort(expr)
	if s == "" {
		return ""
	}
	s = resolveASTAliasSortName(s)
	if strings.HasPrefix(s, "Record_") && (activeRecordTypes == nil || activeRecordTypes[s] == nil) {
		return ""
	}
	return s
}

// matchScrutineeSort returns the SMT sort of a match scrutinee from checked
// CoreTI types or lexically scoped parameter/let variable sorts.
func matchScrutineeSort(scrut core.CoreExpr) string {
	if scrut == nil {
		return ""
	}
	if s := checkedNonAnonSort(scrut); s != "" {
		return s
	}
	switch e := scrut.(type) {
	case *core.Var:
		if vs := activeVarSorts[e.Name]; vs != "" {
			return resolveASTAliasSortName(vs)
		}
		if e.Name == "result" && activeADTContext != nil && activeADTContext.resultSort != "" {
			return resolveASTAliasSortName(activeADTContext.resultSort)
		}
	case *core.VarGlobal:
		if e.Ref.Module == "$encoded" {
			if e.Ref.Name == "result" && activeADTContext != nil && activeADTContext.resultSort != "" {
				return resolveASTAliasSortName(activeADTContext.resultSort)
			}
			for orig, sym := range activeParamRenames {
				if sym == e.Ref.Name {
					if vs := activeVarSorts[orig]; vs != "" {
						return resolveASTAliasSortName(vs)
					}
				}
			}
		}
	case *core.RecordAccess:
		if base := matchScrutineeSort(e.Record); base != "" && activeRecordTypes != nil {
			if info := activeRecordTypes[base]; info != nil {
				return resolveASTAliasSortName(info.FieldSorts[e.Field])
			}
		}
	}
	return checkedSort(scrut)
}

// recordForLiteral is the record sort a literal builds. When more than one
// declared record sort shares the literal's field names (two named record
// aliases with identical fields, or an alias alongside an inline ADT record),
// the literal's checked type, enclosing expected sort, or field sorts must
// select one deterministically; otherwise the function is skipped.
func recordForLiteral(rec *core.Record, expectedSort string) (*RecordTypeInfo, error) {
	names := fieldNamesFromExprMap(rec.Fields)
	candidates := recordCandidatesForFieldNames(names)
	if len(candidates) == 0 {
		return nil, nil
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if want := checkedRecordSortName(rec); want != "" {
		for _, c := range candidates {
			if c.SortName == want {
				return c, nil
			}
		}
	}
	if want := resolveASTAliasSortName(expectedSort); want != "" {
		for _, c := range candidates {
			if c.SortName == want {
				return c, nil
			}
		}
	}
	recType, _ := hofExprType(rec).(*types.TRecord)
	if recType == nil {
		recType = inferRecordTypeFromLiteral(rec)
	}
	if recType != nil {
		if sorts, err := MapRecordFields(recType); err == nil {
			var match []*RecordTypeInfo
			for _, c := range candidates {
				if maps.Equal(c.FieldSorts, sorts) {
					match = append(match, c)
				}
			}
			if len(match) == 1 {
				return match[0], nil
			}
		}
	}
	sortNames := make([]string, len(candidates))
	for i, c := range candidates {
		sortNames[i] = c.SortName
	}
	sort.Strings(sortNames)
	return nil, fmt.Errorf("%w: record construction: fields %v match more than one declared record (%s), and the literal's type does not pick one", ErrUnsupportedConstruct, names, strings.Join(sortNames, ", "))
}

// recordForPattern resolves the record sort for a record pattern in a match.
func recordForPattern(rp *core.RecordPattern, expectedSort string) (*RecordTypeInfo, error) {
	names := make([]string, 0, len(rp.Fields))
	for name := range rp.Fields {
		names = append(names, name)
	}
	sort.Strings(names)

	if want := resolveASTAliasSortName(expectedSort); want != "" && activeRecordTypes != nil {
		if info := activeRecordTypes[want]; info != nil && patternFieldsFitRecord(rp.Fields, info) {
			return info, nil
		}
	}
	candidates := recordCandidatesForFieldNames(names)
	if len(candidates) == 0 && activeRecordTypes != nil {
		for _, info := range activeRecordTypes {
			if info != nil && patternFieldsFitRecord(rp.Fields, info) {
				candidates = append(candidates, info)
			}
		}
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].SortName < candidates[j].SortName
		})
	}
	switch len(candidates) {
	case 0:
		return nil, fmt.Errorf("%w: record pattern: no declared record type has fields %v", ErrUnsupportedConstruct, names)
	case 1:
		return candidates[0], nil
	}
	sortNames := make([]string, len(candidates))
	for i, c := range candidates {
		sortNames[i] = c.SortName
	}
	sort.Strings(sortNames)
	return nil, fmt.Errorf("%w: record pattern: fields %v match more than one declared record (%s), and the scrutinee's type does not pick one", ErrUnsupportedConstruct, names, strings.Join(sortNames, ", "))
}

func patternFieldsFitRecord(fields map[string]core.CorePattern, info *RecordTypeInfo) bool {
	if info == nil || len(fields) == 0 {
		return false
	}
	for name := range fields {
		if _, ok := info.FieldSorts[name]; !ok {
			return false
		}
	}
	return true
}

// recordInfoFromDecl reads a record sort back from its declaration,
// `(declare-datatype R ((mk_R (f1 S1) (f2 S2))))` as DeclareRecordDatatype
// writes it. Anything else (an ADT, a parametric datatype) is nil.
func recordInfoFromDecl(decl string) *RecordTypeInfo {
	es, err := ParseSExprs(decl)
	if err != nil || len(es) != 1 || es[0].Head() != "declare-datatype" || len(es[0].List) != 3 {
		return nil
	}
	name, ctors := es[0].List[1].Atom, es[0].List[2]
	if name == "" || len(ctors.List) != 1 {
		return nil
	}
	ctor := ctors.List[0]
	if ctor.Head() != RecordConstructorName(name) {
		return nil
	}
	info := &RecordTypeInfo{SortName: name, CtorName: ctor.Head(), FieldSorts: map[string]string{}}
	for _, f := range ctor.List[1:] {
		if len(f.List) != 2 || f.List[0].Atom == "" {
			return nil
		}
		info.FieldSorts[f.List[0].Atom] = f.List[1].String()
	}
	info.FieldNames = SortedFieldNamesStr(info.FieldSorts)
	return info
}

// recordLiteralSeed stands for a record literal's field set in the demand
// closure's seeds. It cannot collide with a sort name ("{" is not a symbol
// character); resolveRecordLiteralSeeds replaces it with the sort(s) it names.
func recordLiteralSeed(fields map[string]core.CoreExpr) string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return "{" + strings.Join(names, ",") + "}"
}

// resolveRecordLiteralSeeds replaces each record-literal seed with the sort(s)
// declared for that field set, iterating aliases in sorted name order rather
// than Go map order. If at least one declared record sort with that field set
// is already in seeds (from signatures or checked CoreTI types), no extra
// same-field aliases from unrelated modules are pulled in.
func resolveRecordLiteralSeeds(seeds map[string]bool, aliases map[string]*types.TRecord, extraDecls []string) {
	var literals []string
	for s := range seeds {
		if strings.HasPrefix(s, "{") {
			literals = append(literals, s)
		}
	}
	if len(literals) == 0 {
		return
	}
	sort.Strings(literals)

	inlineBySet := map[string][]string{}
	for _, decl := range extraDecls {
		if info := recordInfoFromDecl(decl); info != nil {
			key := strings.Join(info.FieldNames, ",")
			if !slices.Contains(inlineBySet[key], info.SortName) {
				inlineBySet[key] = append(inlineBySet[key], info.SortName)
			}
		}
	}

	aliasNames := make([]string, 0, len(aliases))
	for name := range aliases {
		aliasNames = append(aliasNames, name)
	}
	sort.Strings(aliasNames)
	aliasBySet := map[string][]string{}
	for _, name := range aliasNames {
		rec := aliases[name]
		names := make([]string, 0, len(rec.Fields))
		for f := range rec.Fields {
			names = append(names, f)
		}
		sort.Strings(names)
		key := strings.Join(names, ",")
		aliasBySet[key] = append(aliasBySet[key], name)
	}

	for _, lit := range literals {
		delete(seeds, lit)
		key := strings.TrimSuffix(strings.TrimPrefix(lit, "{"), "}")
		alreadySeeded := false
		for _, name := range aliasBySet[key] {
			if seeds[name] {
				alreadySeeded = true
				break
			}
		}
		if !alreadySeeded {
			for _, name := range inlineBySet[key] {
				if seeds[name] {
					alreadySeeded = true
					break
				}
			}
		}
		if alreadySeeded {
			continue
		}
		if len(aliasBySet[key]) > 0 {
			for _, name := range aliasBySet[key] {
				seeds[name] = true
			}
		} else {
			for _, name := range inlineBySet[key] {
				seeds[name] = true
			}
		}
	}
}
