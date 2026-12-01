package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// CLI pin for call-site requires in functions with no ensures
// (internal/smt/verify_caller_requires.go). The exit contract is the point:
// by default the finding is an advisory caveat and every command exits as it
// did before (v1.0.0-rc.1 is in soak; a green run stays green); --strict makes
// it a counterexample and fails the run.
const callerRequiresFixture = "internal/smt/testdata/call_requires/noensures.ail"

type callerRequiresRow struct {
	Function   string `json:"function"`
	Status     string `json:"status"`
	ReasonCode string `json:"reason_code"`
	Caveats    []struct {
		Kind string `json:"kind"`
	} `json:"caveats"`
}

func callerRequiresFindings(rows []callerRequiresRow) map[string]string {
	out := map[string]string{}
	for _, r := range rows {
		for _, c := range r.Caveats {
			if c.Kind == smt.CaveatRequiresViolation {
				out[r.Function] = "caveat"
			}
		}
		if r.ReasonCode == "requires_violation" {
			out[r.Function] = r.Status
		}
	}
	return out
}

func TestVerifyCallerRequires_AdvisoryByDefault_ViolationUnderStrict(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable (Windows CI)")
	}
	m0Hermetic(t)
	bin := buildAilang(t)
	findings := []string{"onlyRequires", "trivialEnsures", "uncontracted", "viaHelper"}

	for _, strict := range []bool{false, true} {
		args := []string{"verify", "--json", "--timeout", "3s"}
		if strict {
			args = append(args, "--strict")
		}
		out, errout, exit := runAilangBin(t, bin, append(args, callerRequiresFixture)...)
		var payload struct {
			Outcome string              `json:"outcome"`
			Results []callerRequiresRow `json:"results"`
		}
		if err := json.Unmarshal([]byte(out), &payload); err != nil {
			t.Fatalf("strict=%v JSON: %v\n%s\n%s", strict, err, out, errout)
		}
		got := callerRequiresFindings(payload.Results)
		want, wantExit, wantOutcome := "caveat", 0, "verified"
		if strict {
			want, wantExit, wantOutcome = "counterexample", 1, "counterexample"
		}
		if len(got) != len(findings) {
			t.Errorf("strict=%v: findings %v, want exactly %v", strict, got, findings)
		}
		for _, fn := range findings {
			if got[fn] != want {
				t.Errorf("strict=%v %s: %q, want %q", strict, fn, got[fn], want)
			}
		}
		if exit != wantExit || payload.Outcome != wantOutcome {
			t.Errorf("strict=%v: exit %d outcome %s, want %d %s\n%s", strict, exit, payload.Outcome, wantExit, wantOutcome, errout)
		}
		if notice := strings.Contains(errout, "with no ensures make a call that may break"); notice == strict {
			t.Errorf("strict=%v: advisory stderr notice present=%v\n%s", strict, notice, errout)
		}
	}

	// check --verify: the same rows; uncontracted exports are not in its
	// results, so their advisory findings travel in their own additive field.
	out, errout, exit := runAilangBin(t, bin, "check", "--verify", callerRequiresFixture)
	var check struct {
		Verify struct {
			Outcome              string              `json:"outcome"`
			Results              []callerRequiresRow `json:"results"`
			UncontractedRequires []callerRequiresRow `json:"uncontracted_requires_violations"`
		} `json:"verify"`
	}
	if err := json.Unmarshal([]byte(out), &check); err != nil {
		t.Fatalf("check --verify JSON: %v\n%s\n%s", err, out, errout)
	}
	got := callerRequiresFindings(append(check.Verify.Results, check.Verify.UncontractedRequires...))
	if exit != 0 || check.Verify.Outcome != "verified" || len(got) != len(findings) || len(check.Verify.UncontractedRequires) != 2 {
		t.Errorf("check --verify: exit %d outcome %s findings %v (uncontracted %d), want 0 verified %v (2)\n%s",
			exit, check.Verify.Outcome, got, len(check.Verify.UncontractedRequires), findings, errout)
	}
}

// A call the verifier cannot check (here a record mixed with a bitwise
// operator, outside the scalar-only 64-bit mode) is reported as a
// requires_unchecked note, never dropped — and never fails the run, strict or
// not, since nothing was found. Until 2026-12-01 examples/chess's pieceAt,
// passing an unconstrained square to bit, printed nothing at all.
func TestVerifyCallerRequires_UncheckedCallIsNamedNotDropped(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable (Windows CI)")
	}
	m0Hermetic(t)
	bin := buildAilang(t)
	const fixture = "internal/smt/testdata/call_requires/unchecked.ail"
	kinds := func(rows []callerRequiresRow) map[string]string {
		out := map[string]string{}
		for _, r := range rows {
			for _, c := range r.Caveats {
				out[r.Function] = c.Kind
			}
		}
		return out
	}

	for _, strict := range []bool{false, true} {
		args := []string{"verify", "--json", "--timeout", "3s"}
		if strict {
			args = append(args, "--strict")
		}
		out, errout, exit := runAilangBin(t, bin, append(args, fixture)...)
		var payload struct {
			Outcome string              `json:"outcome"`
			Results []callerRequiresRow `json:"results"`
		}
		if err := json.Unmarshal([]byte(out), &payload); err != nil {
			t.Fatalf("strict=%v JSON: %v\n%s\n%s", strict, err, out, errout)
		}
		got := kinds(payload.Results)
		if got["recordAndBits"] != smt.CaveatRequiresUnchecked {
			t.Errorf("strict=%v recordAndBits: caveat %q, want %q", strict, got["recordAndBits"], smt.CaveatRequiresUnchecked)
		}
		if _, ok := got["guarded"]; ok {
			t.Errorf("strict=%v guarded: caveat %q, want none (checkable and safe)", strict, got["guarded"])
		}
		if exit != 0 || payload.Outcome != "verified" {
			t.Errorf("strict=%v: exit %d outcome %s, want 0 verified\n%s", strict, exit, payload.Outcome, errout)
		}
		if !strings.Contains(errout, "could not be checked") || !strings.Contains(errout, "recordAndBits") {
			t.Errorf("strict=%v: stderr does not name the unchecked function\n%s", strict, errout)
		}
	}

	out, errout, _ := runAilangBin(t, bin, "check", "--verify", fixture)
	var check struct {
		Verify struct {
			Violations []callerRequiresRow `json:"uncontracted_requires_violations"`
			Unchecked  []callerRequiresRow `json:"uncontracted_requires_unchecked"`
		} `json:"verify"`
	}
	if err := json.Unmarshal([]byte(out), &check); err != nil {
		t.Fatalf("check --verify JSON: %v\n%s\n%s", err, out, errout)
	}
	if len(check.Verify.Violations) != 0 || len(check.Verify.Unchecked) != 1 || check.Verify.Unchecked[0].Function != "recordAndBits" {
		t.Errorf("check --verify: violations %+v unchecked %+v, want none and [recordAndBits]", check.Verify.Violations, check.Verify.Unchecked)
	}
}
