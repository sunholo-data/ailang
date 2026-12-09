package iface

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// mapEScheme is std/list.mapE: func[a, b, e](f: a -> b ! {e}, xs: [a]) -> [b] ! {e}.
func mapEScheme(callbackRow, resultRow *types.Row) *types.Scheme {
	a, b := &types.TVar2{Name: "a"}, &types.TVar2{Name: "b"}
	return &types.Scheme{Type: &types.TFunc2{
		Params: []types.Type{
			&types.TFunc2{Params: []types.Type{a}, Return: b, EffectRow: callbackRow},
			&types.TApp{Constructor: &types.TCon{Name: "list"}, Args: []types.Type{a}},
		},
		Return:    &types.TApp{Constructor: &types.TCon{Name: "list"}, Args: []types.Type{b}},
		EffectRow: resultRow,
	}}
}

func openRow(tail string, labels ...string) *types.Row {
	r := &types.Row{Kind: types.EffectRow, Labels: map[string]types.Type{}}
	for _, l := range labels {
		r.Labels[l] = types.TUnit
	}
	if tail != "" {
		r.Tail = &types.RowVar{Name: tail, Kind: types.EffectRow}
	}
	return r
}

func normalized(t *testing.T, s *types.Scheme) FuncJSON {
	t.Helper()
	i := NewIface("std/list")
	i.AddExport("mapE", s, false)
	raw, err := i.ToNormalizedJSON()
	if err != nil {
		t.Fatal(err)
	}
	var j InterfaceJSON
	if err := json.Unmarshal(raw, &j); err != nil {
		t.Fatal(err)
	}
	return j.Funcs[0]
}

// type_rows prints the effect-row variables that type leaves out, callbacks
// included; type itself is unchanged.
func TestTypeRowsRendersRowVariables(t *testing.T) {
	f := normalized(t, mapEScheme(openRow("e"), openRow("e")))
	if f.Type != "((a)->b,list[a])->list[b]" {
		t.Fatalf("type changed: %q", f.Type)
	}
	if want := "((a)->b!{c},list[a])->list[b]!{c}"; f.TypeRows != want {
		t.Fatalf("type_rows = %q, want %q", f.TypeRows, want)
	}

	// Labels and a tail together.
	f = normalized(t, mapEScheme(openRow("e", "IO"), openRow("e", "IO")))
	if want := "((a)->b!{IO|c},list[a])->list[b]!{IO|c}"; f.TypeRows != want {
		t.Fatalf("type_rows = %q, want %q", f.TypeRows, want)
	}

	// A callback whose effects no longer reach the result is a different
	// type_rows, though type is byte-identical: the case the gate exists for.
	g := normalized(t, mapEScheme(openRow("e"), openRow("")))
	if g.Type != "((a)->b,list[a])->list[b]" || g.TypeRows == "((a)->b!{c},list[a])->list[b]!{c}" {
		t.Fatalf("a dropped result row must change type_rows only: %+v", g)
	}

	// No row variables: type_rows is omitted rather than repeating type.
	h := normalized(t, mapEScheme(openRow("", "IO"), openRow("", "IO")))
	if h.TypeRows != "" {
		t.Fatalf("type_rows should be omitted when equal to type, got %q", h.TypeRows)
	}
}

// Recording type_rows must not move any package's interface identity, or a
// publisher on this binary is refused by a validator on the last release
// (PUB005).
func TestTypeRowsIsNotHashed(t *testing.T) {
	with := normalized(t, mapEScheme(openRow("e"), openRow("e")))
	without := with
	without.TypeRows = ""
	hash := func(f FuncJSON) []byte {
		p, err := HashProjection(&InterfaceJSON{Module: "std/list", Schema: SchemaVersion, Funcs: []FuncJSON{f}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if !bytes.Equal(hash(with), hash(without)) {
		t.Fatal("type_rows reached the hash projection")
	}
	for _, sig := range SignatureSet(&InterfaceJSON{Module: "std/list", Funcs: []FuncJSON{with}}) {
		if bytes.Contains([]byte(sig), []byte("!{c}")) {
			t.Fatalf("type_rows reached the signature set: %s", sig)
		}
	}
}
