package stateaudit

import (
	"testing"
)

// TST-STATEM-01
// The RtfState shape: mode compared with and assigned only literals is a
// string mode with exactly its literal set.
func TestRtfStateMode(t *testing.T) {
	r := Audit(loadFixture(t, "rtf_state"))
	fs := pick(r, KindMode, "RtfState", "mode")
	if len(fs) != 1 {
		t.Fatalf("want one mode finding on RtfState.mode, got %+v", r.Findings)
	}
	want := []string{"afterBackslash", "ctrl", "ctrlParam", "hex1", "hex2", "text"}
	if !sameStrings(fs[0].Values, want) {
		t.Errorf("values = %v, want %v", fs[0].Values, want)
	}
	if fs[0].Suggestion != "type Mode = AfterBackslash | Ctrl | CtrlParam | Hex1 | Hex2 | Text" {
		t.Errorf("suggestion = %q", fs[0].Suggestion)
	}
	if len(fs[0].Lines) == 0 {
		t.Error("no evidence lines")
	}
	// ctrlBuf/hexBuf are written from data (the character): not modes.
	for _, f := range []string{"ctrlBuf", "hexBuf"} {
		if got := pick(r, KindMode, "RtfState", f); len(got) != 0 {
			t.Errorf("%s reported as a mode: %+v", f, got)
		}
	}
}

// TST-STATEM-04
// A status field compared once with a parameter is open: not reported.
func TestOpenFieldNotReported(t *testing.T) {
	r := Audit(loadFixture(t, "job_status"))
	if len(pick(r, KindMode, "Job", "status")) != 0 || len(pick(r, KindUnresolved, "Job", "status")) != 0 {
		t.Errorf("open status field reported: %+v", r.Findings)
	}
	// Control: without the comparison with the parameter it is a mode.
	in := loadReplaced(t, "job_status", "if j.status == target then j else ", "")
	fs := pick(Audit(in), KindMode, "Job", "status")
	if len(fs) != 1 || !sameStrings(fs[0].Values, []string{"done", "new", "running"}) {
		t.Errorf("control: want status a mode {done new running}, got %+v", fs)
	}
}

// TST-STATEM-10
// The TexState shape: 9 literals, most through texEnterEnvMode's parameter
// whose every call passes a literal; no size cut-off.
func TestTexStateModeFollowsParameter(t *testing.T) {
	r := Audit(loadFixture(t, "tex_state"))
	fs := pick(r, KindMode, "TexState", "mode")
	if len(fs) != 1 {
		t.Fatalf("want one mode finding on TexState.mode, got %+v", r.Findings)
	}
	want := []string{"none", "equation", "verbatim", "itemize", "enumerate", "tabular", "figure", "abstract", "biblio"}
	if !sameStrings(fs[0].Values, want) {
		t.Errorf("values = %v, want the 9 %v", fs[0].Values, want)
	}
	// A literal that reaches mode only through the helper parameter (never
	// compared, never written directly) is in the set.
	in := loadVariant(t, "tex_state", `pure func texDoc(state: TexState) -> TexState = texEnterEnvMode(state, "document", "document")`)
	fs = pick(Audit(in), KindMode, "TexState", "mode")
	if len(fs) != 1 || !sameStrings(fs[0].Values, append(want, "document")) {
		t.Errorf("parameter-only literal not followed: %+v", fs)
	}
}

// TST-STATEM-13
// One call of the helper passing a non-literal opens the set: not reported.
func TestHelperNonLiteralSuppresses(t *testing.T) {
	in := loadVariant(t, "tex_state", `pure func texEnterFrom(state: TexState, name: string) -> TexState = texEnterEnvMode(state, name, name)`)
	r := Audit(in)
	if got := pick(r, KindMode, "TexState", "mode"); len(got) != 0 {
		t.Errorf("mode reported although one call passes a non-literal: %+v", got)
	}
	if got := pick(r, KindUnresolved, "TexState", "mode"); len(got) != 0 {
		t.Errorf("an open field is data, not unresolved: %+v", got)
	}
}

// A helper used as a value (not only called) cannot have all its calls
// seen: the parameter is open.
func TestEscapedHelperSuppresses(t *testing.T) {
	in := loadVariant(t, "tex_state", `pure func texEnterLater() -> (TexState, string, string) -> TexState = texEnterEnvMode`)
	if got := pick(Audit(in), KindMode, "TexState", "mode"); len(got) != 0 {
		t.Errorf("mode reported although texEnterEnvMode escapes: %+v", got)
	}
}

// TST-STATEM-16
// st.mode passed to a helper that compares it is a shape the matcher does
// not recognise: the field is unresolved, not a closed mode.
func TestUnrecognisedShapeUnresolved(t *testing.T) {
	in := loadVariant(t, "rtf_state", `pure func isText(m: string) -> bool = m == "text"

pure func rtfReset(state: RtfState) -> RtfState = if isText(state.mode) then state else { state | mode: "text" }`)
	r := Audit(in)
	if got := pick(r, KindMode, "RtfState", "mode"); len(got) != 0 {
		t.Errorf("mode reported as closed: %+v", got)
	}
	un := pick(r, KindUnresolved, "RtfState", "mode")
	if len(un) != 1 || un[0].Reason == "" || len(un[0].Lines) == 0 {
		t.Errorf("want mode unresolved with a reason and the line, got %+v", un)
	}
}

// A literal `match` on the mode is a comparison with each literal.
func TestLiteralMatchIsComparison(t *testing.T) {
	in := loadVariant(t, "rtf_state", `pure func rtfName(state: RtfState) -> RtfState =
  match state.mode {
    "text" => { state | mode: "done" },
    _ => state
  }`)
	fs := pick(Audit(in), KindMode, "RtfState", "mode")
	if len(fs) != 1 || !sameStrings(fs[0].Values, []string{"afterBackslash", "ctrl", "ctrlParam", "done", "hex1", "hex2", "text"}) {
		t.Errorf("literal match not read as comparisons: %+v", fs)
	}
}

func TestCtorName(t *testing.T) {
	for in, want := range map[string]string{
		"afterBackslash": "AfterBackslash", "hex-1": "Hex1", "": "Empty", "2col": "V2col", "a b": "AB",
	} {
		if got := ctorName(in); got != want {
			t.Errorf("ctorName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := suggestSumType("mode", []string{"a", "A"}); got != "type Mode = A | A2" {
		t.Errorf("collision: %q", got)
	}
}
