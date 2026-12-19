package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// #2528: map(asInt, getOrElse(getArray(doc, "k"), [])) used to encode the
// empty list literal as (as seq.empty (Seq Int)), causing Z3 to reject the
// script with "Sorts (Seq Json) and (Seq Int) are incompatible".
func TestGetOrElseEmptyListSort(t *testing.T) {
	path := filepath.Join("testdata", "stdlib", "option_empty_list.ail")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report, _ := verifySourceWith(t, path, string(src), smt.VerifyOptions{Verbose: true})
	want := map[string]string{
		"firstLen":          "verified",
		"mappedLen":         "verified",
		"mappedLenLetEmpty": "verified",
	}
	got := map[string]string{}
	for _, r := range report.Results {
		got[r.Function] = r.Status
		if !strings.Contains(r.SMTLib, "(None (as seq.empty (Seq Json)))") {
			t.Errorf("%s: expected (None (as seq.empty (Seq Json))) in SMT-LIB, got:\n%s", r.Function, r.SMTLib)
		}
		if strings.Contains(r.SMTLib, "(None (as seq.empty (Seq Int)))") {
			t.Errorf("%s: unexpected (None (as seq.empty (Seq Int))) in SMT-LIB, got:\n%s", r.Function, r.SMTLib)
		}
		if r.Function == "mappedLenBad" && r.Status == "verified" {
			t.Errorf("%s: false proof (status %q)", r.Function, r.Status)
		}
		if r.Status == "error" {
			t.Errorf("%s: unexpected solver error: %s", r.Function, r.Reason)
		}
	}
	for fn, w := range want {
		if got[fn] != w {
			t.Errorf("%s: status %q, want %q", fn, got[fn], w)
		}
	}
}
