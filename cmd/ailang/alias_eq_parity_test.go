package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// #2318: `deriving (Eq)` on a record alias. `==` crashed the evaluator
// ("derived Eq for P: expected TaggedValue, got *eval.RecordValue") while the
// VM was right, and an alias of such a record (`type Q = P`) was rejected with
// "No instance for Eq[Q]". Every program runs on the evaluator AND the VM and
// must print the same thing.
func TestRecordAliasDerivedEqParity2318(t *testing.T) {
	bin := buildAilang(t)
	dir := filepath.Join("cmd", "ailang", "testdata", "aliaseq")
	cases := []struct{ file, entry, want string }{
		{"recalias.ail", "recordAlias", "true,false,true"},
		{"recalias.ail", "aliasOfAlias", "true,false"},
		{"recalias.ail", "aliasChain", "true,false"},
		{"recalias.ail", "contract", "15"},
		{"imported.ail", "importedAlias", "true,false"},
	}
	for _, c := range cases {
		src := filepath.Join(dir, c.file)
		for _, mode := range [][]string{
			{"run", "--quiet", "--entry", c.entry, src},
			{"run", "--quiet", "--bytecode", "--strict-bytecode", "--entry", c.entry, src},
		} {
			out, stderr, code := runWithStdin(t, bin, "", mode...)
			if code != 0 || strings.TrimSpace(out) != c.want {
				t.Errorf("%s %v: exit=%d out=%q want %q\nstderr: %s", c.entry, mode[:len(mode)-1], code, strings.TrimSpace(out), c.want, stderr)
			}
		}
	}
}

// #1954: derived record equality inside an ensures clause, with the contract
// evaluated (runtime contracts run on the evaluator only). It failed with
// "postcondition evaluation error ... expected TaggedValue, got
// *eval.RecordValue"; for the alias it was a type error.
func TestRecordAliasDerivedEqInContract1954(t *testing.T) {
	bin := buildAilang(t)
	src := filepath.Join("cmd", "ailang", "testdata", "aliaseq", "recalias.ail")
	out, stderr, code := runWithStdin(t, bin, "", "run", "--quiet", "--verify-contracts", "--entry", "contract", src)
	if code != 0 || strings.TrimSpace(out) != "15" {
		t.Errorf("exit=%d out=%q want 15\nstderr: %s", code, strings.TrimSpace(out), stderr)
	}
}

// An alias resolves its target's instance and nothing else: a record that
// never derived Eq still has no ==, and a local P cannot borrow an imported P's
// `deriving (Eq)` through an alias (the bare-name collision that got the first
// fix in #2285 reverted).
func TestRecordAliasWithoutEqRejected2318(t *testing.T) {
	bin := buildAilang(t)
	dir := filepath.Join("cmd", "ailang", "testdata", "aliaseq")
	for _, file := range []string{"noeq.ail", "borrow.ail"} {
		out, stderr, code := runWithStdin(t, bin, "", "check", filepath.Join(dir, file))
		all := out + stderr
		if code == 0 || !strings.Contains(all, "No instance for Eq[Q]") {
			t.Errorf("%s: exit=%d, want non-zero with \"No instance for Eq[Q]\"\noutput: %s", file, code, all)
		}
	}
}
