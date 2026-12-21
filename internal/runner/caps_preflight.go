package runner

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/iface"
)

// ExpandCapsFlag expands any "auto" token inside a comma-separated --caps flag
// (e.g. "auto" or "auto,Process") against the entrypoint's declared effect row.
//
// Under --caps auto, Process is never granted implicitly; if the entrypoint
// declares Process and the caller did not also pass Process explicitly, this
// returns an actionable error pointing to --caps auto,Process.
func ExpandCapsFlag(moduleIface *iface.Iface, entry, rawCaps string) (resolved string, usedAuto bool, err error) {
	if strings.TrimSpace(rawCaps) == "" {
		return "", false, nil
	}

	explicit := map[string]bool{}
	explicitBase := map[string]bool{}
	for _, tok := range strings.Split(rawCaps, ",") {
		name := strings.TrimSpace(tok)
		if name == "" {
			continue
		}
		if name == "auto" {
			usedAuto = true
			continue
		}
		explicit[name] = true
		base := name
		if idx := strings.IndexByte(name, '['); idx != -1 {
			base = strings.TrimSpace(name[:idx])
		}
		explicitBase[base] = true
	}
	if !usedAuto {
		return rawCaps, false, nil
	}

	if EntryDeclaresEffect(moduleIface, entry, "Process") && !explicitBase["Process"] {
		return "", true, fmt.Errorf("auto will not grant Process (it can run any program); pass --caps auto,Process")
	}

	merged := map[string]bool{}
	for _, c := range ResolveAutoCaps(moduleIface, entry) {
		if explicitBase[c] {
			continue // preserve explicit parameterized grant (e.g. FS[mode=read])
		}
		merged[c] = true
	}
	for c := range explicit {
		merged[c] = true
	}
	out := make([]string, 0, len(merged))
	for c := range merged {
		out = append(out, c)
	}
	sort.Strings(out)
	return strings.Join(out, ","), true, nil
}

// capsGap is declared − granted − {Debug} for one entrypoint: the shared
// computation behind the E_CAPS_MISSING refusal and the explicit-grant note.
type capsGap struct {
	required []string // declared effects, minus the Debug ghost effect
	missing  []string // required effects the grant does not cover
	granted  []string // distinct granted names, sorted
}

// entryCapsGap returns the gap, or ok=false when there is nothing to judge:
// the entry declares no effects, or caps names an unknown capability (left
// for GrantCapabilities to report as a typo, #1116).
func entryCapsGap(moduleIface *iface.Iface, entry, caps string) (capsGap, bool) {
	declared := EntryDeclaredEffects(moduleIface, entry)
	if len(declared) == 0 {
		return capsGap{}, false
	}
	granted := map[string]bool{}
	var gap capsGap
	for _, tok := range strings.Split(caps, ",") {
		raw := strings.TrimSpace(tok)
		if raw == "" {
			continue
		}
		spec, err := parseCapSpec(raw)
		if err != nil {
			return capsGap{}, false
		}
		name := spec.Name
		if !granted[name] {
			granted[name] = true
			gap.granted = append(gap.granted, name)
		}
	}
	sort.Strings(gap.granted)
	for _, eff := range declared {
		if ast.IsGhostEffect(eff) {
			continue // ghost effect: always granted in NewEffContext / erased in --release
		}
		gap.required = append(gap.required, eff)
		if !granted[eff] {
			gap.missing = append(gap.missing, eff)
		}
	}
	return gap, true
}

// PreflightEntryCaps applies the v1.0 caps contract
// (design_docs/implemented/v1_0_0/m-v1-caps-explicit-grant-authoritative.md):
//
//   - A grant nobody chose at the command line is pre-flighted: --caps auto
//     (usedAuto), a [bin] shim (it always passes --package-dir), a --policy
//     worker (caps come from the policy file), and an empty grant. A
//     declared-but-ungranted effect refuses the run with E_CAPS_MISSING
//     before any code runs.
//   - An explicit non-empty --caps list typed by a person is authoritative:
//     no refusal. note names the declared-but-ungranted effects (one line) so
//     the narrow grant is visible; the runtime still refuses each ungranted
//     effect at its first use. An effect row is an upper bound, not a promise.
//
// Refusing a deliberately narrow explicit grant only pushed callers to grant
// the maximum: ailang-parse granted AI and Process for a DOCX parse to get
// past it (sunholo-data/ailang-parse#187).
func PreflightEntryCaps(moduleIface *iface.Iface, entry, caps string, usedAuto, unchosenGrant bool) (note string, err error) {
	if !grantChosenExplicitly(caps, usedAuto, unchosenGrant) {
		return "", CheckMissingEntryCaps(moduleIface, entry, caps)
	}
	gap, ok := entryCapsGap(moduleIface, entry, caps)
	if !ok || len(gap.missing) == 0 {
		return "", nil
	}
	granted := make([]string, 0, len(gap.granted))
	for _, c := range gap.granted {
		if !ast.IsGhostEffect(c) { // always granted; required omits it too
			granted = append(granted, c)
		}
	}
	return fmt.Sprintf("entrypoint %q declares effects --caps does not grant: %s (granted %s); the first use of one fails at runtime",
		entryDisplayName(entry), strings.Join(gap.missing, ", "), strings.Join(granted, ", ")), nil
}

// grantChosenExplicitly reports whether a person chose this grant at the
// command line: a non-empty list with no auto token, from neither a shim nor a
// policy. auto today always resolves to the full declared row (minus Process,
// which it refuses), so its pre-flight cannot fire — routing it here anyway
// keeps any future narrowing of auto behind the refusal.
func grantChosenExplicitly(caps string, usedAuto, unchosenGrant bool) bool {
	return !usedAuto && !unchosenGrant && grantsAnything(caps)
}

// grantsAnything reports whether a --caps value grants a real capability once
// blank tokens and the always-granted ghost Debug are dropped. `--caps ,`,
// `--caps " , "` and `--caps Debug` grant nothing, so they take the empty-grant
// refusal like `--caps ""` instead of the authoritative path (#2507 review).
// An unknown name counts as a grant: GrantCapabilities reports the typo.
func grantsAnything(caps string) bool {
	for _, tok := range strings.Split(caps, ",") {
		name := strings.TrimSpace(tok)
		if idx := strings.IndexByte(name, '['); idx != -1 {
			name = strings.TrimSpace(name[:idx])
		}
		if name != "" && !ast.IsGhostEffect(name) {
			return true
		}
	}
	return false
}

func entryDisplayName(entry string) string {
	if entry == "" {
		return "main"
	}
	return entry
}

// CheckMissingEntryCaps performs the static pre-flight capability check before
// executing user code: declared - granted - {Debug}. If any required effect is
// missing, it returns an E_CAPS_MISSING error naming the exact --caps list
// needed so no partial side effects can run. PreflightEntryCaps decides when
// it applies.
//
// Unknown capability names in caps are skipped here so GrantCapabilities can
// surface its dedicated typo diagnostic (#1116). Open row variables only count
// their concrete labels.
func CheckMissingEntryCaps(moduleIface *iface.Iface, entry, caps string) error {
	gap, ok := entryCapsGap(moduleIface, entry, caps)
	if !ok || len(gap.missing) == 0 {
		return nil
	}
	required, missing, grantedList := gap.required, gap.missing, gap.granted

	neededSet := map[string]bool{}
	for _, c := range grantedList {
		neededSet[c] = true
	}
	for _, c := range required {
		neededSet[c] = true
	}
	needed := make([]string, 0, len(neededSet))
	for c := range neededSet {
		needed = append(needed, c)
	}
	sort.Strings(needed)

	grantedDisplay := "none"
	if len(grantedList) > 0 {
		grantedDisplay = strings.Join(grantedList, ", ")
	}
	entryName := entryDisplayName(entry)
	return fmt.Errorf(
		"E_CAPS_MISSING: entrypoint %q declares {%s}; granted {%s}; missing %s (requires capability %s). Re-run with --caps %s",
		entryName,
		strings.Join(required, ", "),
		grantedDisplay,
		strings.Join(missing, ", "),
		strings.Join(missing, ", "),
		strings.Join(needed, ","),
	)
}
