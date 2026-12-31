package loader

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/importhint"
)

// buildIMP010Candidates collects deterministic available export strings and typed
// importhint candidates from a loaded module.
func buildIMP010Candidates(module *LoadedModule) ([]string, []importhint.Candidate) {
	if module == nil {
		return nil, nil
	}
	var available []string
	var candidates []importhint.Candidate
	seen := make(map[string]bool)

	for name, decl := range module.Exports {
		available = append(available, name)
		candidates = append(candidates, importhint.Candidate{
			Name: name,
			Sig:  formatASTFuncSig(decl),
			Kind: "func",
		})
		seen[name] = true
	}
	for name := range module.Types {
		available = append(available, name+" (type)")
		candidates = append(candidates, importhint.Candidate{
			Name: name,
			Sig:  "type",
			Kind: "type",
		})
		seen[name] = true
	}
	for ctorName, typeName := range module.Constructors {
		available = append(available, ctorName+" (ctor)")
		candidates = append(candidates, importhint.Candidate{
			Name: ctorName,
			Sig:  formatASTCtorSig(module.Types[typeName], ctorName, typeName),
			Kind: "ctor",
		})
		seen[ctorName] = true
	}
	for name := range module.Reexports {
		if seen[name] {
			continue
		}
		available = append(available, name)
		candidates = append(candidates, importhint.Candidate{Name: name})
	}
	sort.Strings(available)
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Name < candidates[j].Name })
	return available, candidates
}

func formatASTFuncSig(decl *ast.FuncDecl) string {
	if decl == nil {
		return ""
	}
	hasType := decl.ReturnType != nil
	params := make([]string, len(decl.Params))
	for i, p := range decl.Params {
		if p != nil && p.Type != nil {
			params[i] = p.Type.String()
			hasType = true
		} else {
			params[i] = "_"
		}
	}
	if !hasType {
		return ""
	}
	var paramStr string
	switch len(params) {
	case 0:
		paramStr = "()"
	case 1:
		paramStr = params[0]
	default:
		paramStr = "(" + strings.Join(params, ", ") + ")"
	}
	retStr := "_"
	if decl.ReturnType != nil {
		retStr = decl.ReturnType.String()
	}
	effectStr := ""
	if len(decl.Effects) > 0 {
		effs := make([]string, len(decl.Effects))
		for i := range decl.Effects {
			effs[i] = decl.Effects[i].String()
		}
		effectStr = " ! {" + strings.Join(effs, ", ") + "}"
	}
	return fmt.Sprintf("%s -> %s%s", paramStr, retStr, effectStr)
}

func formatASTCtorSig(typeDecl *ast.TypeDecl, ctorName, typeName string) string {
	res := typeName
	if typeDecl != nil && len(typeDecl.TypeParams) > 0 {
		res = fmt.Sprintf("%s[%s]", typeName, strings.Join(typeDecl.TypeParams, ", "))
	}
	if typeDecl == nil {
		return res
	}
	alg, ok := typeDecl.Definition.(*ast.AlgebraicType)
	if !ok {
		return res
	}
	for _, ctor := range alg.Constructors {
		if ctor.Name != ctorName {
			continue
		}
		if len(ctor.Fields) == 0 {
			return res
		}
		fields := make([]string, len(ctor.Fields))
		for i, f := range ctor.Fields {
			if f != nil && f.Type != nil {
				fields[i] = f.Type.String()
			} else {
				fields[i] = "_"
			}
		}
		if len(fields) == 1 {
			return fmt.Sprintf("%s -> %s", fields[0], res)
		}
		return fmt.Sprintf("(%s) -> %s", strings.Join(fields, ", "), res)
	}
	return res
}

// newIMP010Loader creates an IMP010 error report (symbol not exported)
// Similar to link.newIMP010 but for the loader context
func newIMP010Loader(symbol, modID string, available []string, candidates []importhint.Candidate, span *ast.Span) *errors.Report {
	sortedAvailable := make([]string, len(available))
	copy(sortedAvailable, available)
	sort.Strings(sortedAvailable)

	// The CLI renders only "CODE: Message", so the actionable hint must live in Message to reach
	// an agent reading `ailang check` output. Same hint as the linker path. M-AGENT-STUCK-FIXES M2.
	hint, ranked := importhint.IMP010RankedWithSuggestions(symbol, modID, candidates)
	suggestion := fmt.Sprintf("Check exports in %s. Available: %s",
		modID, strings.Join(sortedAvailable[:min(3, len(sortedAvailable))], ", "))
	confidence := 0.85
	if hint != "" {
		suggestion = strings.TrimPrefix(hint, " — ")
		confidence = 0.95
	}

	data := map[string]any{
		"available_exports": sortedAvailable,
		"module_id":         modID,
		"symbol":            symbol,
	}
	if len(ranked) > 0 {
		data["suggestions"] = ranked
	}

	return &errors.Report{
		Schema:  "ailang.error/v1",
		Code:    "IMP010",
		Phase:   "loader",
		Message: fmt.Sprintf("symbol '%s' not exported by '%s'%s", symbol, modID, hint),
		Span:    span,
		Data:    data,
		Fix: &errors.Fix{
			Suggestion: suggestion,
			Confidence: confidence,
		},
	}
}

// newLDR001 creates an error report for module not found
// Data fields: module_id, search_trace[], similar[] (optional)
func newLDR001(modID string, searchTrace, similar []string, span *ast.Span) *errors.Report {
	// Ensure deterministic ordering
	sortedTrace := make([]string, len(searchTrace))
	copy(sortedTrace, searchTrace)
	sort.Strings(sortedTrace)

	sortedSimilar := make([]string, len(similar))
	copy(sortedSimilar, similar)
	sort.Strings(sortedSimilar)

	data := map[string]any{
		"module_id":    modID,
		"search_trace": sortedTrace,
	}

	// Only add similar if non-empty
	if len(sortedSimilar) > 0 {
		data["similar"] = sortedSimilar
	}

	suggestion := fmt.Sprintf("Check module path '%s' exists", modID)
	if len(sortedSimilar) > 0 {
		suggestion = fmt.Sprintf("Module not found. Similar modules: %s", strings.Join(sortedSimilar[:min(3, len(sortedSimilar))], ", "))
	}

	return &errors.Report{
		Schema:  "ailang.error/v1",
		Code:    "LDR001",
		Phase:   "loader",
		Message: fmt.Sprintf("module not found: %s", modID),
		Span:    span,
		Data:    data,
		Fix: &errors.Fix{
			Suggestion: suggestion,
			Confidence: 0.85,
		},
	}
}

// suggestSimilar finds similar module names based on simple heuristic
func (ml *ModuleLoader) suggestSimilar(want string) []string {
	// Collect all cached module paths
	var all []string
	for cached := range ml.cache {
		all = append(all, cached)
	}

	// Find modules containing any part of the wanted path
	var hits []string
	base := filepath.Base(want)

	for _, s := range all {
		// Check if the cached path contains the base name
		if strings.Contains(s, base) {
			hits = append(hits, s)
			continue
		}
		// Check if any path component matches
		wantParts := strings.Split(want, "/")
		sParts := strings.Split(s, "/")
		for _, wp := range wantParts {
			for _, sp := range sParts {
				if wp == sp && wp != "" {
					hits = append(hits, s)
					break
				}
			}
		}
	}

	// Remove duplicates and sort
	seen := make(map[string]bool)
	var unique []string
	for _, h := range hits {
		if !seen[h] {
			seen[h] = true
			unique = append(unique, h)
		}
	}

	sort.Strings(unique)

	// Return top 5
	if len(unique) > 5 {
		return unique[:5]
	}
	return unique
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
