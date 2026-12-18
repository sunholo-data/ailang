package stateaudit

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

// measuredShapes are the 8 state records measured in ailang-parse (design
// V16), one fixture each.
var measuredShapes = []string{
	"csv_state", "rtf_state", "tex_state", "md_parse_state",
	"pdfpg_xref", "pf_key_state", "html_fmt", "odt_fmt",
}

// loadFile type-checks a fixture file through the pipeline.
func loadFile(t *testing.T, path string) Input {
	t.Helper()
	code, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	in, err := Load(pipeline.Config{DryLink: true, RelaxModules: true, NoCache: true}, pipeline.Source{Code: string(code), Filename: path})
	if err != nil {
		t.Fatalf("%s does not type-check: %v", path, err)
	}
	return in
}

func loadFixture(t *testing.T, name string) Input {
	t.Helper()
	return loadFile(t, filepath.Join("testdata", name+".ail"))
}

// loadVariant type-checks a fixture with extra declarations appended.
func loadVariant(t *testing.T, name, extra string) Input {
	t.Helper()
	code, err := os.ReadFile(filepath.Join("testdata", name+".ail"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name+".ail")
	if err := os.WriteFile(path, []byte(string(code)+"\n"+extra+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return loadFile(t, path)
}

// loadReplaced type-checks a fixture with one piece of source replaced.
func loadReplaced(t *testing.T, name, old, repl string) Input {
	t.Helper()
	code, err := os.ReadFile(filepath.Join("testdata", name+".ail"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(code), old, repl, 1)
	if src == string(code) {
		t.Fatalf("%s: %q not found", name, old)
	}
	path := filepath.Join(t.TempDir(), name+".ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return loadFile(t, path)
}

// pick returns the entries of one kind on record.field ("" matches any).
func pick(r Report, kind Kind, record, field string) []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Kind == kind && (record == "" || f.Record == record) && (field == "" || f.Field == field) {
			out = append(out, f)
		}
	}
	return out
}

func sameStrings(a, b []string) bool {
	a = append([]string(nil), a...)
	b = append([]string(nil), b...)
	sort.Strings(a)
	sort.Strings(b)
	return strings.Join(a, "\x00") == strings.Join(b, "\x00")
}

// M1: every measured-shape fixture type-checks (the `ailang check` gate,
// through the same pipeline), and the pipeline hands over the universe.
func TestFixturesTypeCheck(t *testing.T) {
	for _, name := range measuredShapes {
		t.Run(name, func(t *testing.T) {
			in := loadFixture(t, name)
			if in.Core == nil || in.CoreTI == nil || in.Module == "" {
				t.Fatalf("incomplete input: module %q core %v", in.Module, in.Core != nil)
			}
			if in.Universe == nil {
				t.Errorf("Load returned no constructor universe")
			}
		})
	}
}

// M1: the state records found are exactly the records some function takes
// and returns.
func TestStateRecords(t *testing.T) {
	cases := map[string][]string{
		"csv_state":      {"CsvState"},
		"rtf_state":      {"RtfState"},
		"tex_state":      {"TexState"},
		"md_parse_state": {"MdParseState"},
		"pdfpg_xref":     {"PdfpgXref"},
		"pf_key_state":   {"PfKeyState"},
		"html_fmt":       {"HtmlFmt"}, // Run is built from HtmlFmt, never threaded
		"odt_fmt":        {"OdtFmt"},
	}
	for name, want := range cases {
		w := newWalker(loadFixture(t, name))
		w.run()
		var got []string
		for _, s := range w.stateRecords() {
			got = append(got, s.name)
		}
		if !sameStrings(got, want) {
			t.Errorf("%s: state records %v, want %v", name, got, want)
		}
	}
}

// TST-STATEM-11
// An unannotated helper's `x.mode` (an open row in CoreTI) called with two
// different records is counted as unattributed and attributed to neither.
func TestUntypedHelperUnattributed(t *testing.T) {
	in := loadFixture(t, "untyped_helper")
	w := newWalker(in)
	w.run()
	if got := w.unattributed["mode"]; got != 1 {
		t.Fatalf("unattributed mode accesses = %d, want 1", got)
	}
	for _, a := range w.accesses {
		if a.field == "mode" && a.base == "x" {
			t.Errorf("the helper's access was attributed to %s", a.rec)
		}
	}
	r := Audit(in)
	for _, rec := range []string{"Lexer", "Parser"} {
		fs := pick(r, KindMode, rec, "mode")
		if len(fs) != 1 {
			t.Fatalf("%s.mode: %d mode findings, want 1 (report %+v)", rec, len(fs), r.Findings)
		}
		if fs[0].UnattributedAccesses != 1 {
			t.Errorf("%s.mode: unattributed shown beside = %d, want 1", rec, fs[0].UnattributedAccesses)
		}
	}
}

// Complete reloads with NoCache only when the universe is missing.
func TestCompleteReloadsMissingUniverse(t *testing.T) {
	code, err := os.ReadFile(filepath.Join("testdata", "step_catchall.ail"))
	if err != nil {
		t.Fatal(err)
	}
	// A copy: a run without NoCache writes a compile cache next to the file.
	path := filepath.Join(t.TempDir(), "step_catchall.ail")
	if err := os.WriteFile(path, code, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := pipeline.Config{DryLink: true, RelaxModules: true}
	src := pipeline.Source{Code: string(code), Filename: path}
	in, err := Complete(Input{}, cfg, src)
	if err != nil {
		t.Fatal(err)
	}
	if in.Universe == nil || in.Core == nil {
		t.Fatalf("Complete did not reload: universe %v", in.Universe)
	}
	kept := Input{Universe: in.Universe, Module: "kept"}
	if again, _ := Complete(kept, cfg, src); again.Module != "kept" {
		t.Errorf("Complete reloaded an input that had its universe")
	}
}
