package iface

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

func TestDiffInterfaces_GoldenPairs(t *testing.T) {
	base := &InterfaceJSON{
		Module: "demo/math",
		Schema: SchemaVersion,
		Types: []TypeJSON{
			{Name: "Color", Ctors: []string{"Green", "Red"}},
			{Name: "Point", Alias: "{x: int, y: int}"},
		},
		Funcs: []FuncJSON{
			{Name: "add", Type: "(int, int)->int", Effects: []string{}, Pure: true, IFC: types.EmptyIFCSummary()},
			{Name: "main", Type: "(())->()!{IO}", Effects: []string{"IO"}, Pure: false, IFC: types.EmptyIFCSummary()},
		},
	}

	t.Run("identical_body_only_change_is_none", func(t *testing.T) {
		after := cloneInterfaceJSON(base)
		diff := DiffInterfaces(base, after)

		if diff.Severity != SeverityNone {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityNone)
		}
		if diff.CompileError {
			t.Fatal("compile_error = true, want false")
		}
		if diff.DigestEqual == nil || !*diff.DigestEqual {
			t.Fatalf("digest_equal = %v, want true", diff.DigestEqual)
		}
		if diff.AStatus != StatusAvailable || diff.BStatus != StatusAvailable {
			t.Fatalf("statuses = (%q, %q), want both available", diff.AStatus, diff.BStatus)
		}
		if diff.Funcs == nil || len(diff.Funcs.Added) != 0 || len(diff.Funcs.Removed) != 0 || len(diff.Funcs.Changed) != 0 {
			t.Fatalf("expected empty funcs diff, got %+v", diff.Funcs)
		}
		if diff.Types == nil || len(diff.Types.Added) != 0 || len(diff.Types.Removed) != 0 || len(diff.Types.CtorsChanged) != 0 {
			t.Fatalf("expected empty types diff, got %+v", diff.Types)
		}
	})

	t.Run("unlabelled_ifc_vs_nil_ifc_is_none", func(t *testing.T) {
		v1 := &InterfaceJSON{
			Module: "demo/math",
			Schema: "ailang.iface/v1",
			Types:  base.Types,
			Funcs: []FuncJSON{
				{Name: "add", Type: "(int, int)->int", Effects: []string{}, Pure: true, IFC: nil},
				{Name: "main", Type: "(())->()!{IO}", Effects: []string{"IO"}, Pure: false, IFC: nil},
			},
		}
		diff := DiffInterfaces(v1, base)
		if diff.Severity != SeverityNone {
			t.Fatalf("severity = %q, want %q (unlabelled IFC must not cause spurious diff)", diff.Severity, SeverityNone)
		}
		if diff.DigestEqual == nil || !*diff.DigestEqual {
			t.Fatalf("digest_equal = %v, want true", diff.DigestEqual)
		}
	})

	t.Run("new_export_func_and_type_is_additive", func(t *testing.T) {
		after := cloneInterfaceJSON(base)
		after.Funcs = append(after.Funcs, FuncJSON{
			Name: "sub", Type: "(int, int)->int", Effects: []string{}, Pure: true,
		})
		after.Types = append(after.Types, TypeJSON{
			Name: "Shape", Ctors: []string{"Circle(float)", "Unit"},
		})

		diff := DiffInterfaces(base, after)
		if diff.Severity != SeverityAdditive {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityAdditive)
		}
		if diff.DigestEqual == nil || *diff.DigestEqual {
			t.Fatalf("digest_equal = %v, want false", diff.DigestEqual)
		}
		if !slices.Equal(diff.Funcs.Added, []string{"sub"}) {
			t.Fatalf("funcs.added = %v, want [sub]", diff.Funcs.Added)
		}
		if !slices.Equal(diff.Types.Added, []string{"Shape"}) {
			t.Fatalf("types.added = %v, want [Shape]", diff.Types.Added)
		}
	})

	t.Run("effect_row_change_is_breaking_with_effect_flag", func(t *testing.T) {
		after := cloneInterfaceJSON(base)
		after.Funcs[1].Type = "(())->()!{IO,Net}"
		after.Funcs[1].Effects = []string{"IO", "Net"}

		diff := DiffInterfaces(base, after)
		if diff.Severity != SeverityBreaking {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityBreaking)
		}
		if diff.DigestEqual == nil || *diff.DigestEqual {
			t.Fatalf("digest_equal = %v, want false", diff.DigestEqual)
		}
		if len(diff.Funcs.Changed) != 1 {
			t.Fatalf("funcs.changed len = %d, want 1: %+v", len(diff.Funcs.Changed), diff.Funcs.Changed)
		}
		ch := diff.Funcs.Changed[0]
		if ch.Name != "main" || ch.From != "(())->()!{IO}" || ch.To != "(())->()!{IO,Net}" || !ch.EffectRowChanged {
			t.Fatalf("unexpected FuncChange: %+v", ch)
		}
	})

	t.Run("signature_type_change_without_effect_change_is_breaking", func(t *testing.T) {
		after := cloneInterfaceJSON(base)
		after.Funcs[0].Type = "(int, int)->string"

		diff := DiffInterfaces(base, after)
		if diff.Severity != SeverityBreaking {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityBreaking)
		}
		if len(diff.Funcs.Changed) != 1 {
			t.Fatalf("funcs.changed len = %d, want 1", len(diff.Funcs.Changed))
		}
		ch := diff.Funcs.Changed[0]
		if ch.Name != "add" || ch.From != "(int, int)->int" || ch.To != "(int, int)->string" || ch.EffectRowChanged {
			t.Fatalf("unexpected FuncChange: %+v", ch)
		}
	})

	t.Run("callback_type_rows_effect_change_sets_effect_row_changed", func(t *testing.T) {
		a := &InterfaceJSON{
			Module: "m",
			Funcs: []FuncJSON{
				{
					Name:     "mapE",
					Type:     "((a)->b,list[a])->list[b]",
					TypeRows: "((a)->b!{c},list[a])->list[b]!{c}",
					Effects:  []string{},
					Pure:     true,
				},
			},
		}
		b := &InterfaceJSON{
			Module: "m",
			Funcs: []FuncJSON{
				{
					Name:    "mapE",
					Type:    "((a)->b,list[a])->list[b]",
					Effects: []string{},
					Pure:    true,
				},
			},
		}
		diff := DiffInterfaces(a, b)
		if diff.Severity != SeverityBreaking {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityBreaking)
		}
		if len(diff.Funcs.Changed) != 1 || !diff.Funcs.Changed[0].EffectRowChanged {
			t.Fatalf("expected effect_row_changed=true on TypeRows change, got %+v", diff.Funcs.Changed)
		}
	})

	t.Run("constraints_literals_contracts_ifc_changes_are_breaking", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(*FuncJSON)
		}{
			{"constraint_added", func(f *FuncJSON) { f.Constraints = []string{"Ord[a]"} }},
			{"literal_added", func(f *FuncJSON) { f.Literals = []string{"a"} }},
			{"contract_added", func(f *FuncJSON) { f.Contracts = []string{"ensures: result >= 0"} }},
			{"ifc_label_added", func(f *FuncJSON) {
				s := types.EmptyIFCSummary()
				s.Intrinsic = types.EncodeIFCLabel(types.LabelConst("Secret"))
				f.IFC = s
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				after := cloneInterfaceJSON(base)
				tc.mutate(&after.Funcs[0])
				diff := DiffInterfaces(base, after)
				if diff.Severity != SeverityBreaking {
					t.Fatalf("%s: severity = %q, want %q", tc.name, diff.Severity, SeverityBreaking)
				}
				if len(diff.Funcs.Changed) != 1 || diff.Funcs.Changed[0].Name != "add" {
					t.Fatalf("%s: expected add in funcs.changed, got %+v", tc.name, diff.Funcs.Changed)
				}
				if diff.Funcs.Changed[0].From == diff.Funcs.Changed[0].To {
					t.Fatalf("%s: expected from != to, both %q", tc.name, diff.Funcs.Changed[0].From)
				}
			})
		}
	})

	t.Run("removed_func_and_type_is_breaking", func(t *testing.T) {
		after := cloneInterfaceJSON(base)
		after.Funcs = after.Funcs[:1]
		after.Types = after.Types[:1]

		diff := DiffInterfaces(base, after)
		if diff.Severity != SeverityBreaking {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityBreaking)
		}
		if !slices.Equal(diff.Funcs.Removed, []string{"main"}) {
			t.Fatalf("funcs.removed = %v, want [main]", diff.Funcs.Removed)
		}
		if !slices.Equal(diff.Types.Removed, []string{"Point"}) {
			t.Fatalf("types.removed = %v, want [Point]", diff.Types.Removed)
		}
	})

	t.Run("ctor_change_and_alias_change_are_breaking", func(t *testing.T) {
		after := cloneInterfaceJSON(base)
		after.Types[0].Ctors = []string{"Blue", "Red"}
		after.Types[1].Alias = "{x: int, y: int, z: int}"

		diff := DiffInterfaces(base, after)
		if diff.Severity != SeverityBreaking {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityBreaking)
		}
		if len(diff.Types.CtorsChanged) != 2 {
			t.Fatalf("types.ctors_changed len = %d, want 2: %+v", len(diff.Types.CtorsChanged), diff.Types.CtorsChanged)
		}
		colorCh := diff.Types.CtorsChanged[0]
		if colorCh.Name != "Color" || !slices.Equal(colorCh.Added, []string{"Blue"}) || !slices.Equal(colorCh.Removed, []string{"Green"}) {
			t.Fatalf("unexpected Color TypeChange: %+v", colorCh)
		}
		pointCh := diff.Types.CtorsChanged[1]
		if pointCh.Name != "Point" || pointCh.FromAlias != "{x: int, y: int}" || pointCh.ToAlias != "{x: int, y: int, z: int}" {
			t.Fatalf("unexpected Point TypeChange: %+v", pointCh)
		}
	})

	t.Run("type_params_change_is_breaking", func(t *testing.T) {
		a := &InterfaceJSON{
			Module: "m",
			Types:  []TypeJSON{{Name: "Box", Params: []string{"a"}, Ctors: []string{"Box(a)"}}},
		}
		b := &InterfaceJSON{
			Module: "m",
			Types:  []TypeJSON{{Name: "Box", Params: []string{"a", "b"}, Ctors: []string{"Box(a)"}}},
		}
		diff := DiffInterfaces(a, b)
		if diff.Severity != SeverityBreaking {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityBreaking)
		}
		if len(diff.Types.CtorsChanged) != 1 || !slices.Equal(diff.Types.CtorsChanged[0].FromParams, []string{"a"}) || !slices.Equal(diff.Types.CtorsChanged[0].ToParams, []string{"a", "b"}) {
			t.Fatalf("unexpected params change: %+v", diff.Types.CtorsChanged)
		}
	})

	t.Run("breaking_dominates_additive", func(t *testing.T) {
		after := cloneInterfaceJSON(base)
		after.Funcs = []FuncJSON{
			after.Funcs[0],
			{Name: "brandNew", Type: "()->int", Effects: []string{}, Pure: true},
		}
		diff := DiffInterfaces(base, after)
		if diff.Severity != SeverityBreaking {
			t.Fatalf("severity = %q, want %q", diff.Severity, SeverityBreaking)
		}
		if !slices.Equal(diff.Funcs.Added, []string{"brandNew"}) || !slices.Equal(diff.Funcs.Removed, []string{"main"}) {
			t.Fatalf("unexpected funcs diff: %+v", diff.Funcs)
		}
	})
}

func TestDiffInterfaces_DeterminismAndNoMutation(t *testing.T) {
	sorted := &InterfaceJSON{
		Module: "m",
		Types: []TypeJSON{
			{Name: "A", Ctors: []string{"X", "Y"}},
			{Name: "B", Ctors: []string{"P", "Q"}},
		},
		Funcs: []FuncJSON{
			{Name: "alpha", Type: "()->()!{FS,IO}", Effects: []string{"FS", "IO"}},
			{Name: "beta", Type: "(int)->int", Pure: true},
		},
	}
	unsorted := &InterfaceJSON{
		Module: "m",
		Types: []TypeJSON{
			{Name: "B", Ctors: []string{"Q", "P"}},
			{Name: "A", Ctors: []string{"Y", "X"}},
		},
		Funcs: []FuncJSON{
			{Name: "beta", Type: "(int)->int", Pure: true},
			{Name: "alpha", Type: "()->()!{FS,IO}", Effects: []string{"IO", "FS"}},
		},
	}

	diff1 := DiffInterfaces(sorted, unsorted)
	if diff1.Severity != SeverityNone {
		t.Fatalf("reordered identical interfaces produced severity=%q, want none", diff1.Severity)
	}
	// Verify inputs were not mutated in place.
	if unsorted.Funcs[0].Name != "beta" || unsorted.Funcs[1].Effects[0] != "IO" {
		t.Fatalf("DiffInterfaces mutated caller's input slices: %+v", unsorted.Funcs)
	}

	// Byte-for-byte determinism on repeated marshaling.
	b1, err := diff1.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON: %v", err)
	}
	b2, err := DiffInterfaces(sorted, unsorted).ToJSON()
	if err != nil {
		t.Fatalf("ToJSON(2): %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic JSON:\n%s\nvs\n%s", b1, b2)
	}
	// Empty slices marshal as [], never null.
	if !strings.Contains(string(b1), `"added": []`) || !strings.Contains(string(b1), `"ctors_changed": []`) {
		t.Fatalf("expected empty JSON arrays, got:\n%s", b1)
	}
}

func TestDiffInterfaces_UnavailableAndNilContract(t *testing.T) {
	valid := &InterfaceJSON{Module: "m"}

	cases := []struct {
		name      string
		diff      *IfaceDiff
		wantAStat SideStatus
		wantBStat SideStatus
	}{
		{"a_nil", DiffInterfaces(nil, valid), StatusSnapshotMissing, StatusAvailable},
		{"b_nil", DiffInterfaces(valid, nil), StatusAvailable, StatusSnapshotMissing},
		{"both_nil", DiffInterfaces(nil, nil), StatusSnapshotMissing, StatusSnapshotMissing},
		{"b_compile_failed", UnavailableDiff("before.ail", "after.ail", StatusAvailable, StatusCompileFailed), StatusAvailable, StatusCompileFailed},
		{"a_compile_failed", UnavailableDiff("before.ail", "after.ail", StatusCompileFailed, StatusAvailable), StatusCompileFailed, StatusAvailable},
		{"both_compile_failed", UnavailableDiff("before.ail", "after.ail", StatusCompileFailed, StatusCompileFailed), StatusCompileFailed, StatusCompileFailed},
		{"missing_snapshot", UnavailableDiff("before.ail", "after.ail", StatusSnapshotMissing, StatusAvailable), StatusSnapshotMissing, StatusAvailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.diff
			if d.Severity != SeverityUnavailable {
				t.Fatalf("severity = %q, want %q", d.Severity, SeverityUnavailable)
			}
			if !d.CompileError {
				t.Fatal("compile_error = false, want true")
			}
			if d.AStatus != tc.wantAStat || d.BStatus != tc.wantBStat {
				t.Fatalf("statuses = (%q, %q), want (%q, %q)", d.AStatus, d.BStatus, tc.wantAStat, tc.wantBStat)
			}
			if d.DigestEqual != nil {
				t.Fatalf("digest_equal = %v, want nil (omitted) on unavailable diff", *d.DigestEqual)
			}
			if d.Funcs != nil || d.Types != nil {
				t.Fatalf("funcs/types must be nil on unavailable diff, got %+v / %+v", d.Funcs, d.Types)
			}

			raw, err := d.ToJSON()
			if err != nil {
				t.Fatalf("ToJSON: %v", err)
			}
			var decoded map[string]any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("invalid JSON: %v\n%s", err, raw)
			}
			if _, hasDigest := decoded["digest_equal"]; hasDigest {
				t.Fatalf("unavailable diff must omit digest_equal, got:\n%s", raw)
			}
			if val, ok := decoded["funcs"]; !ok || val != nil {
				t.Fatalf("unavailable diff must marshal funcs as null, got:\n%s", raw)
			}
			if val, ok := decoded["types"]; !ok || val != nil {
				t.Fatalf("unavailable diff must marshal types as null, got:\n%s", raw)
			}
		})
	}
}

func TestDiffSeverity_TotalOrdering(t *testing.T) {
	order := []DiffSeverity{
		SeverityNone,
		SeverityAdditive,
		SeverityBreaking,
		SeverityUnavailable,
	}
	for i := 0; i < len(order)-1; i++ {
		if !(order[i].Rank() < order[i+1].Rank()) {
			t.Fatalf("expected %q (rank %d) < %q (rank %d)",
				order[i], order[i].Rank(), order[i+1], order[i+1].Rank())
		}
	}
	if DiffSeverity("bogus").Rank() != -1 {
		t.Fatalf("expected unknown severity rank -1, got %d", DiffSeverity("bogus").Rank())
	}
}

func cloneInterfaceJSON(src *InterfaceJSON) *InterfaceJSON {
	raw, err := json.Marshal(src)
	if err != nil {
		panic(err)
	}
	var dst InterfaceJSON
	if err := json.Unmarshal(raw, &dst); err != nil {
		panic(err)
	}
	return &dst
}
