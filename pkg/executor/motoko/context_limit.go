package motoko

import "strings"

// contextLimitSourcePayload decodes the `context_limit_source` object emitted
// on motoko main's step-0 `context_limit_resolved` event (ABI 8.0 DST core).
type contextLimitSourcePayload struct {
	Arm           string `json:"arm,omitempty"`
	Origin        string `json:"origin,omitempty"`
	ProfileMiss   string `json:"profile_miss,omitempty"`
	CatalogueMiss string `json:"catalogue_miss,omitempty"`
	Model         string `json:"model,omitempty"`
}

// formatContextLimitSource normalizes motoko main's `context_limit_source`
// payload into (arm, canonicalSource).
//
//   - Resolved arms (`profile`, `catalogue`, `override`, `env`, ...):
//     `<arm>:<origin-or-model>` (or `<arm>` when neither is set), omitting any
//     earlier fallback stage's `*_absent` note (e.g. a `catalogue` hit after
//     `profile_key_absent` reports `catalogue:<model>`).
//   - Unresolved / unknown arms (`arm == ""` or `arm == "unknown"`):
//     `unknown:<profile_miss>/<catalogue_miss>` so operators and validity gates
//     immediately see why `context_limit` fell through to 0 (Row 22a).
func formatContextLimitSource(src *contextLimitSourcePayload) (string, string) {
	if src == nil {
		return "", ""
	}
	arm := strings.TrimSpace(src.Arm)
	origin := strings.TrimSpace(src.Origin)
	model := strings.TrimSpace(src.Model)
	pMiss := strings.TrimSpace(src.ProfileMiss)
	cMiss := strings.TrimSpace(src.CatalogueMiss)

	if arm == "" || arm == "unknown" {
		var misses []string
		if pMiss != "" {
			misses = append(misses, pMiss)
		}
		if cMiss != "" {
			misses = append(misses, cMiss)
		}
		if len(misses) > 0 {
			return "unknown", "unknown:" + strings.Join(misses, "/")
		}
		if arm == "unknown" {
			return "unknown", "unknown"
		}
		return "", ""
	}

	detail := origin
	if detail == "" {
		detail = model
	}
	if detail != "" {
		return arm, arm + ":" + detail
	}
	return arm, arm
}

// extractCompactionAIApplied reads `cumulative.compaction_ai_applied` from an
// ABI 8.0 `state_delta` or `run_summary` raw event map.
func extractCompactionAIApplied(raw map[string]any) (int, bool) {
	if raw == nil {
		return 0, false
	}
	cum, ok := raw["cumulative"].(map[string]any)
	if !ok || cum == nil {
		return 0, false
	}
	n, ok := cum["compaction_ai_applied"].(float64)
	if !ok || n < 0 {
		return 0, false
	}
	return int(n), true
}
