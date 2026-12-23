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
		// A field of alias type in a `deriving (Eq)` declaration (review of
		// #2533): constructor fields, record fields, lists of the alias, an
		// alias of a record that did not derive Eq, and an imported target.
		{"fields.ail", "ctorField", "true,false,false"},
		{"fields.ail", "recordField", "true,false,false"},
		{"imported.ail", "importedField", "true,false"},
	}
	for _, c := range cases {
		src := filepath.Join(dir, c.file)
		for _, mode := range [][]string{
			{"run", "--evaluator", "--quiet", "--entry", c.entry, src},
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

// Behaviour guards, not a test of the mechanism: an alias gets its target's
// == and nothing more. A record that never derived Eq still has none, a local
// P gets none from an imported P of the same name, and a deriving declaration
// cannot reach a function field through an alias. (Since SOUND-1 the record
// path of Eq synthesis is module-keyed too, so these hold whether the alias
// step resolves to P's TCon or exposes the stamped record.)
func TestRecordAliasWithoutEqRejected2318(t *testing.T) {
	bin := buildAilang(t)
	dir := filepath.Join("cmd", "ailang", "testdata", "aliaseq")
	for _, c := range []struct{ file, want string }{
		{"noeq.ail", "No instance for Eq[Q]"},
		{"borrow.ail", "No instance for Eq[Q]"},
		{"fieldsneg.ail", "cannot derive Eq for H"},
	} {
		out, stderr, code := runWithStdin(t, bin, "", "check", filepath.Join(dir, c.file))
		all := out + stderr
		if code == 0 || !strings.Contains(all, c.want) {
			t.Errorf("%s: exit=%d, want non-zero with %q\noutput: %s", c.file, code, c.want, all)
		}
	}
}

// The interpolation desugar's concat_String join is hygienic, like its show
// wrapper: neither a top-level func nor a local let named concat_String
// captures "${...}" (#2533 review). Before, the local let printed "LOCAL" for
// the second string.
func TestInterpolationJoinIsHygienic(t *testing.T) {
	bin := buildAilang(t)
	src := filepath.Join("cmd", "ailang", "testdata", "interphygiene", "hijack.ail")
	for _, mode := range [][]string{
		{"run", "--evaluator", "--quiet", "--entry", "interp", src},
		{"run", "--quiet", "--bytecode", "--strict-bytecode", "--entry", "interp", src},
	} {
		out, stderr, code := runWithStdin(t, bin, "", mode...)
		if code != 0 || strings.TrimSpace(out) != "a5b|c5d|LOCAL" {
			t.Errorf("%v: exit=%d out=%q want a5b|c5d|LOCAL\nstderr: %s", mode[:len(mode)-1], code, strings.TrimSpace(out), stderr)
		}
	}
}
