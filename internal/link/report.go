package link

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/importhint"
	"github.com/sunholo-data/ailang/internal/types"
)

// buildIfaceCandidates collects deterministic available export strings and typed
// importhint candidates from a compiled module interface.
func buildIfaceCandidates(ifc *iface.Iface) ([]string, []importhint.Candidate) {
	if ifc == nil {
		return nil, nil
	}
	var available []string
	var candidates []importhint.Candidate

	for name, item := range ifc.Exports {
		available = append(available, name)
		sig := ""
		if item != nil && item.Type != nil && item.Type.Type != nil {
			sig = types.SafeTypeString(item.Type.Type)
		}
		candidates = append(candidates, importhint.Candidate{
			Name: name,
			Sig:  sig,
			Kind: "func",
		})
	}
	for name := range ifc.Types {
		available = append(available, name+" (type)")
		candidates = append(candidates, importhint.Candidate{
			Name: name,
			Sig:  "type",
			Kind: "type",
		})
	}
	for name, ctor := range ifc.Constructors {
		available = append(available, name+" (ctor)")
		candidates = append(candidates, importhint.Candidate{
			Name: name,
			Sig:  formatIfaceCtorSig(ctor),
			Kind: "ctor",
		})
	}
	sort.Strings(available)
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Name < candidates[j].Name })
	return available, candidates
}

func formatIfaceCtorSig(ctor *iface.ConstructorScheme) string {
	if ctor == nil {
		return ""
	}
	res := ctor.TypeName
	if ctor.ResultType != nil {
		res = types.SafeTypeString(ctor.ResultType)
	}
	if len(ctor.FieldTypes) == 0 {
		return res
	}
	if len(ctor.FieldTypes) == 1 {
		return fmt.Sprintf("%s -> %s", types.SafeTypeString(ctor.FieldTypes[0]), res)
	}
	fields := make([]string, len(ctor.FieldTypes))
	for i, ft := range ctor.FieldTypes {
		fields[i] = types.SafeTypeString(ft)
	}
	return fmt.Sprintf("(%s) -> %s", strings.Join(fields, ", "), res)
}

// newIMP010 creates an error report for missing export
// Data fields: symbol, module_id, available_exports[], search_trace[], suggestions[] (optional)
func newIMP010(symbol, modID string, available []string, candidates []importhint.Candidate, trace []string, span *ast.Span) *errors.Report {
	// Ensure deterministic ordering
	sortedAvailable := make([]string, len(available))
	copy(sortedAvailable, available)
	sort.Strings(sortedAvailable)

	sortedTrace := make([]string, len(trace))
	copy(sortedTrace, trace)
	sort.Strings(sortedTrace)

	// The CLI renders only "CODE: Message" (Fix.Suggestion is not shown in text mode), so the
	// actionable hint must live in Message to reach an agent reading `ailang check` output.
	hint, ranked := importhint.IMP010RankedWithSuggestions(symbol, modID, candidates)
	suggestion := fmt.Sprintf("Check exports in %s or import an existing symbol", modID)
	confidence := 0.85
	if hint != "" {
		suggestion = strings.TrimPrefix(hint, " — ")
		confidence = 0.95
	}

	data := map[string]any{
		"available_exports": sortedAvailable,
		"module_id":         modID,
		"search_trace":      sortedTrace,
		"symbol":            symbol,
	}
	if len(ranked) > 0 {
		data["suggestions"] = ranked
	}

	return &errors.Report{
		Schema:  "ailang.error/v1",
		Code:    "IMP010",
		Phase:   "link",
		Message: fmt.Sprintf("symbol '%s' not exported by '%s'%s", symbol, modID, hint),
		Span:    span,
		Data:    data,
		Fix: &errors.Fix{
			Suggestion: suggestion,
			Confidence: confidence,
		},
	}
}

// newIMP011 creates an error report for import conflict
// Data fields: symbol, module_id, providers[]
func newIMP011(symbol, modID string, providers []string, span *ast.Span) *errors.Report {
	// Ensure deterministic ordering
	sortedProviders := make([]string, len(providers))
	copy(sortedProviders, providers)
	sort.Strings(sortedProviders)

	// Build provider rows with canonical structure
	providerRows := make([]map[string]string, len(sortedProviders))
	for i, p := range sortedProviders {
		providerRows[i] = map[string]string{
			"export":    symbol,
			"module_id": p,
		}
	}

	return &errors.Report{
		Schema:  "ailang.error/v1",
		Code:    "IMP011",
		Phase:   "link",
		Message: fmt.Sprintf("import conflict for '%s'", symbol),
		Span:    span,
		Data: map[string]any{
			"module_id": modID,
			"providers": providerRows,
			"symbol":    symbol,
		},
		Fix: &errors.Fix{
			Suggestion: "Import only one provider of the symbol (use selective imports)",
			Confidence: 0.9,
		},
	}
}

// newIMP012 creates an error report for unsupported import form (namespace imports)
// Data fields: module_id, import_syntax
func newIMP012(modID, importSyntax string, span *ast.Span) *errors.Report {
	return &errors.Report{
		Schema:  "ailang.error/v1",
		Code:    "IMP012",
		Phase:   "link",
		Message: "namespace imports not yet supported",
		Span:    span,
		Data: map[string]any{
			"import_syntax": importSyntax,
			"module_id":     modID,
		},
		Fix: &errors.Fix{
			Suggestion: fmt.Sprintf("Use selective import: import %s (symbol1, symbol2)", modID),
			Confidence: 0.9,
		},
	}
}
