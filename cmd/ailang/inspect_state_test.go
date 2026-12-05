package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TST-STATEM-06
// Regression surface: `inspect --json` without --state is unchanged on
// examples/ — no `state` key — and --state only adds that key: removing it
// from the --state output gives back the default output byte for byte. The
// agent format likewise only gains `state:` blocks.
func TestInspectStateIsAdditive(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "examples", "*.ail"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	checked := 0
	for _, f := range files {
		var plain bytes.Buffer
		if err := runInspectCommandTo([]string{f, "--json", "--relax-modules"}, &plain); err != nil {
			continue // an example that does not type-check (some are deliberate)
		}
		checked++
		if strings.Contains(plain.String(), `"state"`) {
			t.Errorf("%s: default inspect output has a state key", f)
		}
		var withState bytes.Buffer
		if err := runInspectCommandTo([]string{f, "--json", "--relax-modules", "--state"}, &withState); err != nil {
			t.Errorf("%s: --state failed where the default succeeded: %v", f, err)
			continue
		}
		var rep inspectReport
		if err := json.Unmarshal(withState.Bytes(), &rep); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for i := range rep.Files {
			if rep.Files[i].State == nil {
				t.Errorf("%s: --state output has no state key", f)
			}
			rep.Files[i].State = nil
		}
		var stripped strings.Builder
		enc := json.NewEncoder(&stripped)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			t.Fatal(err)
		}
		if stripped.String() != plain.String() {
			t.Errorf("%s: --state changed more than the state key", f)
		}

		var agentPlain, agentState bytes.Buffer
		if err := runInspectCommandTo([]string{f, "--relax-modules"}, &agentPlain); err != nil {
			t.Fatal(err)
		}
		if err := runInspectCommandTo([]string{f, "--relax-modules", "--state"}, &agentState); err != nil {
			t.Fatal(err)
		}
		if got := stateBlock.ReplaceAllString(agentState.String(), ""); got != agentPlain.String() {
			t.Errorf("%s: agent output changed beyond the state: block", f)
		}
	}
	if checked < 10 {
		t.Fatalf("only %d examples type-checked; the regression surface is too small", checked)
	}
}

var stateBlock = regexp.MustCompile(`(?m)^state:\n(  .*\n)*`)

// The agent block appears only for files with findings and names them.
func TestInspectStateAgentBlock(t *testing.T) {
	// Copies: inspect without NoCache writes a compile cache next to the file.
	testdata := t.TempDir()
	for _, name := range []string{"csv_state.ail", "odt_fmt.ail"} {
		code, err := os.ReadFile(filepath.Join("..", "..", "internal", "stateaudit", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(testdata, name), code, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	csv := filepath.Join(testdata, "csv_state.ail")
	var out bytes.Buffer
	if err := runInspectCommandTo([]string{csv, "--relax-modules", "--state"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "state:\n  CsvState: pendQ ⇒ inQ — (inQ=false, pendQ=true) is never constructed") {
		t.Errorf("missing implied-flag line:\n%s", out.String())
	}
	odt := filepath.Join(testdata, "odt_fmt.ail")
	out.Reset()
	if err := runInspectCommandTo([]string{odt, "--relax-modules", "--state"}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "state:") {
		t.Errorf("state: block for a file without findings:\n%s", out.String())
	}
	out.Reset()
	if err := runInspectCommandTo([]string{odt, "--json", "--relax-modules", "--state"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"state": []`) {
		t.Errorf("--state --json must carry an empty state array for a clean file:\n%s", out.String())
	}
}
