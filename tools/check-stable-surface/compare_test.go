package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The gate's controls (m-v1-release-gates §4.6): every rule has an arm that
// must go red, and every allowed change an arm that must stay green. A gate
// that is green on a real break is worse than no gate.

func baseline() map[string]*Golden {
	return map[string]*Golden{
		"std/list": {
			Module: "std/list",
			Funcs: []GoldenFunc{
				{Name: "map", Type: "((a)->b,list[a])->list[b]", Effects: []string{}, Tier: "stable"},
				{Name: "mapE", Type: "((a)->b,list[a])->list[b]", Effects: []string{}, Tier: "stable"},
				{Name: "head", Type: "(list[a])->Option[a]", Effects: []string{}, Tier: "stable", Contracts: []string{"requires true"}},
				{Name: "chunk", Type: "(int,list[a])->list[list[a]]", Effects: []string{}, Tier: "experimental"},
			},
			Types: []GoldenType{
				{Name: "Order", Ctors: []string{"Asc", "Desc"}, Tier: "stable"},
				{Name: "Pair", Params: []string{"a", "b"}, Alias: "{fst: a, snd: b}", Tier: "stable"},
			},
		},
		"std/io": {
			Module: "std/io",
			Funcs: []GoldenFunc{
				{Name: "println", Type: "(string)->()!{IO}", Effects: []string{"IO"}, Tier: "stable"},
			},
		},
		"std/lab": {
			Module: "std/lab",
			Funcs:  []GoldenFunc{{Name: "probe", Type: "()->int", Effects: []string{}, Tier: "experimental"}},
		},
	}
}

// The baseline predates type_rows; mapE's open row is recorded separately.
var baseRows = map[string]string{"std/list.mapE": "((a)->b!{c},list[a])->list[b]!{c}"}

// head returns a deep-enough copy of the baseline with type_rows filled in, as
// a re-freeze on the new binary writes it.
func head() map[string]*Golden {
	h := baseline()
	for i, f := range h["std/list"].Funcs {
		if f.Name == "mapE" {
			h["std/list"].Funcs[i].TypeRows = baseRows["std/list.mapE"]
		}
	}
	return h
}

func funcByName(g *Golden, name string) *GoldenFunc {
	for i := range g.Funcs {
		if g.Funcs[i].Name == name {
			return &g.Funcs[i]
		}
	}
	return nil
}

func breakingItems(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		if f.Breaking {
			out = append(out, f.Item+" "+f.Kind)
		}
	}
	return out
}

func TestCompare(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(h map[string]*Golden)
		want   []string // breaking findings, "item kind"
	}{
		{"unchanged (type_rows newly recorded)", func(map[string]*Golden) {}, nil},
		{"remove Stable export", func(h map[string]*Golden) {
			g := h["std/list"]
			g.Funcs = g.Funcs[1:]
		}, []string{"std/list.map removed"}},
		{"re-type Stable export", func(h map[string]*Golden) {
			funcByName(h["std/list"], "map").Type = "((a)->b,list[a])->Array[b]"
		}, []string{"std/list.map retyped"}},
		{"add a class constraint", func(h map[string]*Golden) {
			funcByName(h["std/list"], "map").Constraints = []string{"Ord[a]"}
		}, []string{"std/list.map retyped"}},
		{"add an effect label", func(h map[string]*Golden) {
			f := funcByName(h["std/io"], "println")
			f.Type, f.Effects = "(string)->()!{FS,IO}", []string{"FS", "IO"}
		}, []string{"std/io.println retyped"}},
		{"effect labels change but the type string does not", func(h map[string]*Golden) {
			funcByName(h["std/io"], "println").Effects = []string{"FS", "IO"}
		}, []string{"std/io.println effects"}},
		{"callback row no longer reaches the result", func(h map[string]*Golden) {
			funcByName(h["std/list"], "mapE").TypeRows = "((a)->b!{c},list[a])->list[b]"
		}, []string{"std/list.mapE effects"}},
		{"callback becomes closed (type_rows dropped)", func(h map[string]*Golden) {
			funcByName(h["std/list"], "mapE").TypeRows = ""
		}, []string{"std/list.mapE effects"}},
		{"lower a Stable tier", func(h map[string]*Golden) {
			funcByName(h["std/list"], "map").Tier = "experimental"
		}, []string{"std/list.map tier-lowered"}},
		{"re-tier then remove (cannot launder)", func(h map[string]*Golden) {
			g := h["std/list"]
			g.Funcs = g.Funcs[1:]
			g.Types[0].Tier = "experimental"
		}, []string{"std/list.map removed", "std/list.Order tier-lowered"}},
		{"add a constructor to a Stable type", func(h map[string]*Golden) {
			h["std/list"].Types[0].Ctors = []string{"Asc", "Desc", "Unordered"}
		}, []string{"std/list.Order ctors"}},
		{"change a Stable record alias", func(h map[string]*Golden) {
			h["std/list"].Types[1].Alias = "{first: a, second: b}"
		}, []string{"std/list.Pair alias"}},
		{"drop a type parameter", func(h map[string]*Golden) {
			h["std/list"].Types[1].Params = []string{"a"}
		}, []string{"std/list.Pair retyped"}},
		{"remove a module with Stable exports", func(h map[string]*Golden) {
			delete(h, "std/io")
		}, []string{"std/io removed"}},

		{"add a Stable export", func(h map[string]*Golden) {
			g := h["std/list"]
			g.Funcs = append(g.Funcs, GoldenFunc{Name: "zip3", Type: "(list[a],list[b],list[c])->list[(a,b,c)]", Tier: "stable"})
		}, nil},
		{"add a module", func(h map[string]*Golden) {
			h["std/new"] = &Golden{Module: "std/new", Funcs: []GoldenFunc{{Name: "x", Type: "()->int", Tier: "stable"}}}
		}, nil},
		{"Experimental to Stable", func(h map[string]*Golden) {
			funcByName(h["std/list"], "chunk").Tier = "stable"
		}, nil},
		{"change an Experimental export", func(h map[string]*Golden) {
			funcByName(h["std/list"], "chunk").Type = "(int,list[a])->Array[list[a]]"
		}, nil},
		{"remove an Experimental export", func(h map[string]*Golden) {
			g := h["std/list"]
			g.Funcs = g.Funcs[:3]
		}, nil},
		{"remove a module with no Stable export", func(h map[string]*Golden) {
			delete(h, "std/lab")
		}, nil},
		{"[a] spelled list[a]", func(h map[string]*Golden) {
			funcByName(h["std/list"], "head").Type = "([a])->Option[a]"
		}, nil},
		{"constructor order and spacing", func(h map[string]*Golden) {
			h["std/list"].Types[0].Ctors = []string{"Desc", "Asc"}
			h["std/list"].Types[1].Alias = "{fst:a, snd:b}"
		}, nil},
		{"contract change is reported, not failed", func(h map[string]*Golden) {
			funcByName(h["std/list"], "head").Contracts = []string{"requires length(xs) > 0"}
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := head()
			tc.mutate(h)
			got := breakingItems(Compare(baseline(), h, baseRows))
			if strings.Join(got, "; ") != strings.Join(tc.want, "; ") {
				t.Fatalf("breaking findings = %q, want %q", got, tc.want)
			}
		})
	}
}

// Without the baseline's rows the gate cannot compare row variables, so it
// must not try: a head that merely records type_rows for the first time is
// not a break. This is the gap stability/baseline-type-rows/ closes.
func TestCompareWithoutBaselineRowsSkipsRows(t *testing.T) {
	if got := breakingItems(Compare(baseline(), head(), nil)); len(got) != 0 {
		t.Fatalf("type_rows recorded for the first time read as a break: %q", got)
	}
	h := head()
	funcByName(h["std/list"], "mapE").TypeRows = "((a)->b!{c},list[a])->list[b]"
	if got := breakingItems(Compare(baseline(), h, nil)); len(got) != 0 {
		t.Fatalf("without baseline rows, row changes are not measurable; got %q", got)
	}
}

func TestContractChangeIsANotice(t *testing.T) {
	h := head()
	funcByName(h["std/list"], "head").Contracts = []string{"requires length(xs) > 0"}
	fs := Compare(baseline(), h, baseRows)
	if len(fs) != 1 || fs[0].Kind != "contracts" || fs[0].Breaking {
		t.Fatalf("want one non-breaking contracts finding, got %+v", fs)
	}
}

func TestNormalizeType(t *testing.T) {
	for in, want := range map[string]string{
		"([a])->[b]":            "(list[a])->list[b]",
		"Map[b,list[a]]":        "Map[b,list[a]]",
		"[[a]]":                 "list[list[a]]",
		"(a, b) -> Option[ a ]": "(a,b)->Option[a]",
	} {
		if got := NormalizeType(in); got != want {
			t.Errorf("NormalizeType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOverrides(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "overrides.toml")
	write := func(s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if ovs, err := LoadOverrides(filepath.Join(dir, "absent.toml")); err != nil || ovs != nil {
		t.Fatalf("missing file: want no overrides and no error, got %v, %v", ovs, err)
	}

	write(`[[override]]
item = "std/list.map"
baseline = "v1.0.0"
reason = "soundness fix"
issue = "#1"
approved_by = "Mark"

[[override]]
item = "std/io"
baseline = "v1.0.0"
reason = "module retired"
issue = "#2"
approved_by = "Mark"
`)
	ovs, err := LoadOverrides(p)
	if err != nil || len(ovs) != 2 {
		t.Fatalf("LoadOverrides: %v, %d", err, len(ovs))
	}
	for _, c := range []struct {
		item, baseline string
		want           bool
	}{
		{"std/list.map", "v1.0.0", true},
		{"std/list.map", "v1.1.0", false}, // expires with its baseline
		{"std/list.mapE", "v1.0.0", false},
		{"std/io.println", "v1.0.0", true}, // module-level covers its items
		{"std/iox.read", "v1.0.0", false},  // ...and only its own
	} {
		got := false
		for _, o := range ovs {
			got = got || o.covers(c.item, c.baseline)
		}
		if got != c.want {
			t.Errorf("covers(%s, %s) = %v, want %v", c.item, c.baseline, got, c.want)
		}
	}

	write(`[[override]]
item = "std/list.map"
baseline = "v1.0.0"
reason = "no issue or approver"
`)
	if _, err := LoadOverrides(p); err == nil || !strings.Contains(err.Error(), "approved_by, issue") {
		t.Fatalf("incomplete override: want an error naming the missing fields, got %v", err)
	}

	write(`[[override]]
item = "std/list.map"
baseline = "v1.0.0"
reason = "r"
issue = "#1"
approved_by = "Mark"
aproved = "typo"
`)
	if _, err := LoadOverrides(p); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("unknown key: want an error, got %v", err)
	}
}
