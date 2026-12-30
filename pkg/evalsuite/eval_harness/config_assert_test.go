package eval_harness

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAssertResolvedProfile is M4's core: a row must measure what it claims to
// measure. All ten cloud motoko entries spent weeks silently defaulting to the
// `dogfood` profile — running without ailang_docs/microrag and with a verify
// gate that cannot work in a benchmark workspace — while models.yml advertised
// "DP7 verifier + microRAG context". Nothing detected it because the claim was
// never compared to reality.
func TestAssertResolvedProfile(t *testing.T) {
	tests := []struct {
		name       string
		claimed    string
		resolved   string
		wantValid  bool
		wantReason string
	}{
		{
			name: "match", claimed: "cloud", resolved: "cloud", wantValid: true,
		},
		{
			// The exact production bug.
			name: "claimed cloud but ran dogfood", claimed: "cloud", resolved: "dogfood",
			wantValid: false, wantReason: ReasonConfigMismatch,
		},
		{
			// Executors that broadcast nothing must be unaffected — M4 is
			// opt-in per executor, exactly like the canary.
			name:    "no resolved value: cannot assert, so do not fail",
			claimed: "cloud", resolved: "", wantValid: true,
		},
		{
			// models.yml sets no motoko_profile: nothing was claimed, so there
			// is nothing to contradict.
			name: "no claim: nothing to contradict", claimed: "", resolved: "ollama", wantValid: true,
		},
		{
			name: "neither present", claimed: "", resolved: "", wantValid: true,
		},
		{
			// models.yml omitting motoko_profile means the executor default
			// ("dogfood"), so an explicit "dogfood" resolution is consistent.
			name:    "empty claim resolving to the default is fine",
			claimed: "", resolved: "dogfood", wantValid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := AssertResolvedProfile(tt.claimed, tt.resolved)

			if tt.wantValid {
				if v != nil && !v.Valid {
					t.Fatalf("expected no mismatch, got invalid(%s)", v.Reason)
				}
				return
			}
			if v == nil || v.Valid {
				t.Fatalf("expected a mismatch to be flagged, got %+v", v)
			}
			if v.Reason != tt.wantReason {
				t.Errorf("reason = %q, want %q", v.Reason, tt.wantReason)
			}
		})
	}
}

// TestAssertResolvedProfile_MessageNamesBothSides: an operator reading the
// banked row must be able to see WHAT was claimed and WHAT ran, without
// re-deriving it from two other files.
func TestAssertResolvedProfile_MessageNamesBothSides(t *testing.T) {
	v := AssertResolvedProfile("cloud", "dogfood")
	if v == nil {
		t.Fatal("expected a mismatch")
	}
	if got := v.Detail; got == "" {
		t.Fatal("mismatch must carry a detail naming both sides")
	}
	for _, want := range []string{"cloud", "dogfood"} {
		if !strings.Contains(v.Detail, want) {
			t.Errorf("detail %q must name %q", v.Detail, want)
		}
	}
}

func intPtr(n int) *int { return &n }

// TestAssertResolvedContextLimit pins Motoko Mission Queue Row 22a: a motoko
// main run that resolves context_limit=0 (or arm=unknown / *_absent) runs
// compaction and token budgets blind and must be quarantined as config_mismatch,
// while non-motoko / pre-ABI-8.0 runs (nil limit) stay unaffected.
func TestAssertResolvedContextLimit(t *testing.T) {
	tests := []struct {
		name       string
		limit      *int
		source     string
		wantValid  bool
		wantReason string
	}{
		{
			name:      "unmeasured (non-motoko or pre-ABI-8.0)",
			limit:     nil,
			source:    "",
			wantValid: true,
		},
		{
			name:      "profile-resolved 131072 (ollama_microrag)",
			limit:     intPtr(131072),
			source:    "profile:.motoko/config/ollama_microrag/config.json",
			wantValid: true,
		},
		{
			name:      "profile-resolved 16384 (ollama_12b)",
			limit:     intPtr(16384),
			source:    "profile:.motoko/config/ollama_12b/config.json",
			wantValid: true,
		},
		{
			name:      "catalogue-resolved 262144",
			limit:     intPtr(262144),
			source:    "catalogue:qwen3.8:27b-mxfp8",
			wantValid: true,
		},
		{
			name:       "Row 22a exact defect: context_limit=0 with profile_key_absent/catalogue_absent",
			limit:      intPtr(0),
			source:     "unknown:profile_key_absent/catalogue_absent",
			wantValid:  false,
			wantReason: ReasonConfigMismatch,
		},
		{
			name:       "zero limit even without source string",
			limit:      intPtr(0),
			source:     "",
			wantValid:  false,
			wantReason: ReasonConfigMismatch,
		},
		{
			name:       "positive limit with unknown arm is contradictory",
			limit:      intPtr(131072),
			source:     "unknown:profile_key_absent/catalogue_absent",
			wantValid:  false,
			wantReason: ReasonConfigMismatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := AssertResolvedContextLimit(tt.limit, tt.source)
			if tt.wantValid {
				if v != nil && !v.Valid {
					t.Fatalf("expected valid, got invalid(%s): %s", v.Reason, v.Detail)
				}
				return
			}
			if v == nil || v.Valid {
				t.Fatalf("expected invalid(%s), got %+v", tt.wantReason, v)
			}
			if v.Reason != tt.wantReason {
				t.Errorf("reason = %q, want %q", v.Reason, tt.wantReason)
			}
			if v.Detail == "" {
				t.Errorf("detail must explain the blind context_limit failure")
			}
		})
	}
}

// TestAssertMotokoResolvedConfig_AndJSONRoundTrip verifies combined Clause 4 +
// Row 22a validation and ensures RunMetrics serializes an explicit 0
// `resolved_context_limit` while omitting `nil` (Iteration 27 pointer rule).
func TestAssertMotokoResolvedConfig_AndJSONRoundTrip(t *testing.T) {
	if v := AssertMotokoResolvedConfig("cloud", "dogfood", intPtr(262144), "profile"); v == nil || v.Reason != ReasonConfigMismatch {
		t.Fatalf("expected profile mismatch to fail first, got %+v", v)
	}
	if v := AssertMotokoResolvedConfig("cloud", "cloud", intPtr(0), "unknown:profile_key_absent/catalogue_absent"); v == nil || v.Reason != ReasonConfigMismatch {
		t.Fatalf("expected blind 0 context_limit to fail, got %+v", v)
	}
	if v := AssertMotokoResolvedConfig("cloud", "cloud", intPtr(262144), "profile:.motoko/config/cloud/config.json"); v != nil {
		t.Fatalf("expected valid cloud config to pass, got %+v", v)
	}

	// Nil pointer must omit resolved_context_limit on the wire.
	unmeasured := RunMetrics{ID: "b1"}
	bNil, err := json.Marshal(unmeasured)
	if err != nil {
		t.Fatalf("Marshal nil: %v", err)
	}
	if strings.Contains(string(bNil), "resolved_context_limit") {
		t.Errorf("nil ResolvedContextLimit must be omitted from JSON; got %s", string(bNil))
	}

	// Explicit 0 must NOT be omitted by omitempty (that is why the field is *int).
	blindZero := RunMetrics{
		ID:                         "b2",
		ResolvedContextLimit:       intPtr(0),
		ResolvedContextLimitSource: "unknown:profile_key_absent/catalogue_absent",
	}
	bZero, err := json.Marshal(blindZero)
	if err != nil {
		t.Fatalf("Marshal zero: %v", err)
	}
	if !strings.Contains(string(bZero), `"resolved_context_limit":0`) && !strings.Contains(string(bZero), `"resolved_context_limit": 0`) {
		t.Errorf("explicit 0 ResolvedContextLimit was dropped from JSON: %s", string(bZero))
	}
}
