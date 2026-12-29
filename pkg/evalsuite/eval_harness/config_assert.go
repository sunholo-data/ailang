package eval_harness

import (
	"fmt"
	"strings"
)

// DefaultMotokoProfile mirrors the executor's fallback when models.yml sets no
// motoko_profile (see internal/executor/motoko/motoko.go). Kept here so the
// assertion can tell "claimed nothing, got the default" (fine) apart from
// "claimed X, got Y" (a real contradiction).
const DefaultMotokoProfile = "dogfood"

// AssertResolvedProfile compares what models.yml CLAIMED a run would use
// against what the subject reports it ACTUALLY loaded, and returns an invalid
// marker when they contradict each other. Returns nil when there is nothing to
// flag.
//
// # WHY THIS EXISTS
//
// All ten cloud motoko entries set no motoko_profile, so they silently fell
// through to `dogfood` — motoko's own self-hosting profile. They ran with
// neither ailang_docs nor microrag, and with a verify gate (`make check_core`)
// that only works inside the motoko repo and is meaningless in a benchmark
// workspace. Meanwhile their models.yml descriptions advertised "DP7 verifier +
// microRAG context + extensions". The rows were real measurements of something,
// just not of the thing they claimed. Nothing caught it for weeks because the
// claim was never compared against reality.
//
// Reading the resolved value from the subject's own step-0 broadcast — rather
// than from the config we passed in — is what makes this a check rather than a
// tautology.
//
// Both "" cases are deliberately permissive:
//   - resolved == "" means the executor does not broadcast a profile, so there
//     is nothing to compare. M4 is opt-in per executor, like the canary.
//   - claimed == "" means models.yml asserted nothing, so nothing is
//     contradicted whatever the subject loaded.
func AssertResolvedProfile(claimed, resolved string) *Validity {
	if claimed == "" || resolved == "" {
		return nil
	}
	if claimed == resolved {
		return nil
	}
	v := MarkInvalid(ReasonConfigMismatch)
	v.Detail = fmt.Sprintf(
		"models.yml claimed motoko_profile %q but the run resolved profile %q — this row does not measure what it says it does",
		claimed, resolved)
	return v
}

// AssertResolvedContextLimit checks the step-0 context window resolution
// reported by the subject (Motoko Mission Row 22a). Returns nil when there is
// nothing to flag, or Validity{Valid:false, Reason:ReasonConfigMismatch} when
// the subject reported an unresolved context limit (<=0, or an "unknown" /
// "*_absent" resolution arm), meaning compaction and context-budget logic ran
// blind.
//
// Permissive on absence: limit == nil means the executor did not emit
// context_limit_resolved (older motoko or non-motoko harnesses), so nothing is
// flagged. Observed *limit == 0 IS flagged — the pointer separates "unmeasured"
// from "resolved to zero". A catalogue hit that also carries a diagnostic
// profile_miss=profile_key_absent note stays valid because its resolution arm
// is "catalogue", not "unknown" / "*_absent".
func AssertResolvedContextLimit(limit *int, source string) *Validity {
	if limit == nil {
		return nil
	}
	trimmed := strings.TrimSpace(source)
	arm := contextLimitResolutionArm(trimmed)
	unresolvedArm := arm == "unknown" || strings.HasSuffix(arm, "_absent")
	if *limit > 0 && !unresolvedArm {
		return nil
	}
	v := MarkInvalid(ReasonConfigMismatch)
	if *limit <= 0 {
		if trimmed != "" {
			v.Detail = fmt.Sprintf(
				"motoko resolved context_limit=%d (%s) — compaction and context-budget logic ran blind (Motoko Mission Row 22a)",
				*limit, trimmed)
		} else {
			v.Detail = fmt.Sprintf(
				"motoko resolved context_limit=%d — compaction and context-budget logic ran blind (Motoko Mission Row 22a)",
				*limit)
		}
		return v
	}
	v.Detail = fmt.Sprintf(
		"motoko reported context_limit=%d with unresolved source %q — resolution arm must not be unknown or *_absent (Motoko Mission Row 22a)",
		*limit, trimmed)
	return v
}

// contextLimitResolutionArm returns the leading resolution arm token from a
// formatted context_limit_source string (e.g. "catalogue" from
// "catalogue (model=..., profile_miss=profile_key_absent)").
func contextLimitResolutionArm(source string) string {
	if source == "" {
		return ""
	}
	if i := strings.IndexAny(source, " \t("); i >= 0 {
		return strings.TrimSpace(source[:i])
	}
	return source
}
