package runner

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

// ResolveAutoCaps returns the effect labels on the entry function's declared
// effect row, sorted — what `--caps auto` grants. Process is excluded because
// it grants arbitrary host command execution; callers must opt in explicitly.
func ResolveAutoCaps(moduleIface *iface.Iface, entry string) []string {
	declared := EntryDeclaredEffects(moduleIface, entry)
	caps := make([]string, 0, len(declared))
	for _, name := range declared {
		if name == "Process" {
			continue
		}
		caps = append(caps, name)
	}
	return caps
}

// EntryDeclaredEffects returns all concrete effect labels declared on the
// resolved entrypoint function's effect row, sorted. Returns empty when the
// entrypoint cannot be resolved or is pure.
func EntryDeclaredEffects(moduleIface *iface.Iface, entry string) []string {
	funcType := resolveEntryFuncType(moduleIface, entry)
	if funcType == nil || funcType.EffectRow == nil {
		return []string{}
	}

	caps := make([]string, 0, len(funcType.EffectRow.Labels))
	for name := range funcType.EffectRow.Labels {
		caps = append(caps, name)
	}
	sort.Strings(caps)
	return caps
}

// EntryDeclaresEffect reports whether the resolved entrypoint declares effectName.
func EntryDeclaresEffect(moduleIface *iface.Iface, entry, effectName string) bool {
	for _, name := range EntryDeclaredEffects(moduleIface, entry) {
		if name == effectName {
			return true
		}
	}
	return false
}

// resolveEntryFuncType mirrors ExecuteModuleEntrypoint's entrypoint resolution
// so auto-caps and pre-flight checks inspect the exact function that will run.
func resolveEntryFuncType(moduleIface *iface.Iface, entry string) *types.TFunc2 {
	if moduleIface == nil {
		return nil
	}
	if item, ok := moduleIface.GetExport(entry); ok && item != nil && item.Type != nil {
		if ft, isFn := item.Type.Type.(*types.TFunc2); isFn {
			return ft
		}
		return nil
	}
	if entry != "main" {
		return nil
	}
	var zeroArg []string
	for name, exp := range moduleIface.Exports {
		if exp != nil && exp.Type != nil {
			if ft, isFn := exp.Type.Type.(*types.TFunc2); isFn && len(ft.Params) == 0 {
				zeroArg = append(zeroArg, name)
			}
		}
	}
	if len(zeroArg) == 1 {
		return moduleIface.Exports[zeroArg[0]].Type.Type.(*types.TFunc2)
	}
	if len(zeroArg) > 1 {
		for _, name := range zeroArg {
			if name == "test" {
				return moduleIface.Exports[name].Type.Type.(*types.TFunc2)
			}
		}
	}
	return nil
}

// CapsList is the comma-separated list of capabilities `--caps` accepts, in the
// order the help text shows them. Every `--caps` usage string must be built from
// this constant: four hand-typed copies drifted apart and none named Process,
// so agents grepping `ailang --help` concluded the effect did not exist (#1137).
const CapsList = "IO,FS,Net,Env,Process,Clock,AI,Stream,SharedMem,SharedIndex,Secret,Trace,DOM,Msg,Cog"

// CapSpec is a parsed `--caps` entry such as `FS` or `FS[mode=read]`.
type CapSpec struct {
	Name   string // Base effect name (e.g., "FS", "IO")
	Mode   string // Optional mode parameter ("read", "write", or "" if omitted)
	HasArg bool   // True if bracketed parameters were supplied
}

// parseCapSpec parses a single `--caps` token. Bare names take the unchanged
// types.IsKnownEffect path; bracketed parameters currently support only
// FS[mode=read] and FS[mode=write] (issue #2590, M1). Malformed brackets,
// unknown effects, unknown keys, or invalid values fail loudly.
func parseCapSpec(raw string) (CapSpec, error) {
	openIdx := strings.IndexByte(raw, '[')
	if openIdx == -1 {
		if strings.IndexByte(raw, ']') != -1 {
			return CapSpec{}, fmt.Errorf("malformed capability %q in --caps (unmatched ']'); valid: %s", raw, CapsList)
		}
		if !types.IsKnownEffect(raw) {
			msg := fmt.Sprintf("unknown capability %q in --caps", raw)
			if hint := closestCapability(raw); hint != "" {
				msg += fmt.Sprintf(" (did you mean %s?)", hint)
			}
			return CapSpec{}, fmt.Errorf("%s; valid: %s", msg, CapsList)
		}
		return CapSpec{Name: raw}, nil
	}
	if !strings.HasSuffix(raw, "]") {
		return CapSpec{}, fmt.Errorf("malformed capability %q in --caps (expected Name[key=val])", raw)
	}
	name := strings.TrimSpace(raw[:openIdx])
	if !types.IsKnownEffect(name) {
		msg := fmt.Sprintf("unknown capability %q in --caps", name)
		if hint := closestCapability(name); hint != "" {
			msg += fmt.Sprintf(" (did you mean %s?)", hint)
		}
		return CapSpec{}, fmt.Errorf("%s; valid: %s", msg, CapsList)
	}
	if name != "FS" {
		return CapSpec{}, fmt.Errorf("capability %q does not support parameters in --caps (only FS[mode=read] and FS[mode=write] are supported)", raw)
	}
	inner := strings.TrimSpace(raw[openIdx+1 : len(raw)-1])
	if inner == "" {
		return CapSpec{}, fmt.Errorf("malformed capability %q in --caps (empty parameter list; expected FS[mode=read] or FS[mode=write])", raw)
	}
	spec := CapSpec{Name: name, HasArg: true}
	for _, part := range strings.Split(inner, ",") {
		part = strings.TrimSpace(part)
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return CapSpec{}, fmt.Errorf("malformed parameter %q in capability %q (expected mode=read or mode=write)", part, raw)
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "mode" {
			return CapSpec{}, fmt.Errorf("unknown parameter %q in capability %q (only mode=read and mode=write are supported)", k, raw)
		}
		if v != "read" && v != "write" {
			return CapSpec{}, fmt.Errorf("invalid mode %q in capability %q (expected read or write)", v, raw)
		}
		if spec.Mode != "" && spec.Mode != v {
			return CapSpec{}, fmt.Errorf("conflicting mode parameters in capability %q", raw)
		}
		spec.Mode = v
	}
	return spec, nil
}

// ParseCapabilities validates a resolved --caps list without granting anything.
// Package quality checks use the same syntax and conflict rules as the runtime.
func ParseCapabilities(caps string) ([]CapSpec, error) {
	var specs []CapSpec
	seenModes := map[string]string{} // cap name -> effective mode ("read" or "write")
	for _, capTok := range strings.Split(caps, ",") {
		capTok = strings.TrimSpace(capTok)
		if capTok == "" {
			continue
		}
		spec, err := parseCapSpec(capTok)
		if err != nil {
			return nil, err
		}
		effectiveMode := spec.Mode
		if effectiveMode == "" && spec.Name == "FS" {
			effectiveMode = "write"
		}
		if spec.Name == "FS" {
			if prev, exists := seenModes["FS"]; exists && prev != effectiveMode {
				return nil, fmt.Errorf("conflicting FS capabilities in --caps: cannot combine %q with mode=%s (use either FS[mode=read] or FS)", capTok, prev)
			}
			seenModes["FS"] = effectiveMode
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

// GrantCapabilities parses the --caps string and grants each name to the effect
// context. An unknown name or invalid/conflicting parameter is an error and
// NOTHING is granted: --caps is a security boundary (a script's `IO,FS` is the
// reason it cannot reach the network), and a typo used to run silently with the
// capability missing (#1116).
func GrantCapabilities(effCtx *effects.EffContext, caps string) error {
	specs, err := ParseCapabilities(caps)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		c := effects.NewCapability(spec.Name)
		if spec.Mode != "" {
			c.Meta["mode"] = spec.Mode
		}
		effCtx.Grant(c)
		if spec.Name == "FS" && spec.Mode == "read" {
			effCtx.Env.FSReadOnly = true
		}
	}
	// M-SECRET-REMOTE-APPROVAL-WIRING: in cloud mode, gate secret() behind a
	// networked human approval. No-op (un-gated) for local runs. Covers every
	// run path, since they all configure capabilities through here.
	return attachCloudSecretApprover(effCtx)
}

// closestCapability suggests a documented capability for a misspelt one: a
// case-insensitive match first, else the nearest by edit distance within 2.
func closestCapability(name string) string {
	best, bestDist := "", 3
	for _, c := range strings.Split(CapsList, ",") {
		if strings.EqualFold(c, name) {
			return c
		}
		if d := editDistance(strings.ToLower(c), strings.ToLower(name)); d < bestDist {
			best, bestDist = c, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
