package stateaudit

import (
	"testing"
)

func impliedPairs(r Report) [][2]string {
	var out [][2]string
	for _, f := range pick(r, KindImpliedFlag, "", "") {
		out = append(out, [2]string{f.Field, f.Implies})
	}
	return out
}

// TST-STATEM-02
// The CsvState shape: pendQ set true only under an inQ guard and cleared
// together with inQ, so pendQ ⇒ inQ — and nothing else.
func TestCsvStateImpliedFlag(t *testing.T) {
	r := Audit(loadFixture(t, "csv_state"))
	got := impliedPairs(r)
	if len(got) != 1 || got[0] != [2]string{"pendQ", "inQ"} {
		t.Fatalf("implied flags = %v, want [pendQ ⇒ inQ]", got)
	}
	f := pick(r, KindImpliedFlag, "CsvState", "pendQ")[0]
	if f.WithinModule {
		t.Error("CsvState is not exported; the finding is not module-scoped")
	}
	if len(f.Lines) == 0 {
		t.Error("no evidence lines")
	}
}

// TST-STATEM-03
// The HtmlFmt shape: independent formatting flags, nothing reported.
func TestHtmlFmtNothing(t *testing.T) {
	r := Audit(loadFixture(t, "html_fmt"))
	if r.HasFindings() {
		t.Errorf("HtmlFmt: findings %+v", r.Findings)
	}
	if got := impliedPairs(Audit(loadFixture(t, "odt_fmt"))); len(got) != 0 {
		t.Errorf("OdtFmt: implied flags %v", got)
	}
}

// TST-STATEM-09
// The PfKeyState shape: all four combinations constructed, no implied flag.
func TestPfKeyStateNothing(t *testing.T) {
	r := Audit(loadFixture(t, "pf_key_state"))
	if got := impliedPairs(r); len(got) != 0 {
		t.Errorf("PfKeyState: implied flags %v", got)
	}
	if r.HasFindings() {
		t.Errorf("PfKeyState: findings %+v", r.Findings)
	}
}

// TST-STATEM-14
// The CsvState shape plus one update writing pendQ from a parameter: an
// unclassified write, the pair is not reported.
func TestParameterWriteSuppresses(t *testing.T) {
	in := loadVariant(t, "csv_state", `pure func csvForce(st: CsvState, flag: bool) -> CsvState = { st | pendQ: flag }`)
	if got := impliedPairs(Audit(in)); len(got) != 0 {
		t.Errorf("implied flags %v despite a parameter write", got)
	}
}

// TST-STATEM-15
// A construction {inQ: true, pendQ: true} preserves pendQ ⇒ inQ.
func TestBothTruePreserves(t *testing.T) {
	in := loadVariant(t, "csv_state", `pure func csvQuoted() -> CsvState = { cells: [], buf: [], inQ: true, wasQ: true, pendQ: true }`)
	got := impliedPairs(Audit(in))
	found := false
	for _, p := range got {
		if p == [2]string{"pendQ", "inQ"} {
			found = true
		}
	}
	if !found {
		t.Errorf("pendQ ⇒ inQ lost after a {inQ: true, pendQ: true} construction: %v", got)
	}
}

// TST-STATEM-17
// An update {st | inQ: false} that does not clear pendQ can create
// (inQ=false, pendQ=true): not reported.
func TestClearingAWithoutBSuppresses(t *testing.T) {
	in := loadVariant(t, "csv_state", `pure func csvClose(st: CsvState) -> CsvState = { st | inQ: false }`)
	if got := impliedPairs(Audit(in)); len(got) != 0 {
		t.Errorf("implied flags %v despite inQ: false without clearing pendQ", got)
	}
}

// The same update under a guard establishing not st.pendQ preserves it.
func TestClearingAUnderNotBGuardPreserves(t *testing.T) {
	in := loadVariant(t, "csv_state", `pure func csvClose(st: CsvState) -> CsvState = if not st.pendQ then { st | inQ: false } else st`)
	got := impliedPairs(Audit(in))
	if len(got) != 1 || got[0] != [2]string{"pendQ", "inQ"} {
		t.Errorf("implied flags %v, want [pendQ ⇒ inQ] (guarded by not st.pendQ)", got)
	}
}

// pendQ: true under a guard on a DIFFERENT base does not preserve.
func TestGuardOnOtherBaseSuppresses(t *testing.T) {
	in := loadVariant(t, "csv_state", `pure func csvMix(st: CsvState, other: CsvState) -> CsvState = if other.inQ then { st | pendQ: true } else st`)
	if got := impliedPairs(Audit(in)); len(got) != 0 {
		t.Errorf("implied flags %v despite a guard on another record", got)
	}
}

// An exported state record's finding holds within this module only.
func TestExportedRecordWithinModule(t *testing.T) {
	in := loadFixture(t, "csv_state")
	in.ExportedTypes = map[string]bool{"CsvState": true}
	fs := pick(Audit(in), KindImpliedFlag, "CsvState", "pendQ")
	if len(fs) != 1 || !fs[0].WithinModule {
		t.Errorf("want within_module on an exported record, got %+v", fs)
	}
}
