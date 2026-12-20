package core

import "testing"

func TestADTFactoryName_RoundTrip(t *testing.T) {
	cases := []struct {
		module, typ, ctor, name string
	}{
		{"q/a", "T", "A", "make_T::A@q/a"},
		{"pkg/acme/shapes/types/shape", "Shape", "Circle", "make_Shape::Circle@pkg/acme/shapes/types/shape"},
		{"std/result", "Season", "LOW_SEASON", "make_Season::LOW_SEASON@std/result"},
		{"", "Option", "Some", "make_Option::Some"},
		// Issue #2379: underscores in type or constructor names must not collide or mis-split.
		{"lib/k", "A_B", "C", "make_A_B::C@lib/k"},
		{"lib/k", "A", "B_C", "make_A::B_C@lib/k"},
		{"probe", "T0_0", "Ka", "make_T0_0::Ka@probe"},
		{"probe", "T0_0", "Kb", "make_T0_0::Kb@probe"},
	}
	for _, c := range cases {
		name := ADTFactoryName(c.module, c.typ, c.ctor)
		if name != c.name {
			t.Errorf("ADTFactoryName(%q,%q,%q) = %q, want %q", c.module, c.typ, c.ctor, name, c.name)
		}
		if key := ADTFactoryKey(c.module, c.typ, c.ctor); key != "$adt."+c.name {
			t.Errorf("ADTFactoryKey = %q", key)
		}
		m, ty, ct, ok := ParseADTFactoryName(name)
		if !ok || m != c.module || ty != c.typ || ct != c.ctor {
			t.Errorf("ParseADTFactoryName(%q) = %q %q %q %v", name, m, ty, ct, ok)
		}
		base, mod := SplitADTFactoryModule(name)
		if mod != c.module || ADTFactoryDisplayName(name) != base || base != "make_"+c.typ+ADTFactorySeparator+c.ctor {
			t.Errorf("SplitADTFactoryModule(%q) = %q %q", name, base, mod)
		}
		if !IsADTFactory(GlobalRef{Module: ADTModule, Name: name}) {
			t.Errorf("IsADTFactory(%q) = false", name)
		}
	}
	if ADTFactoryName("lib/k", "A_B", "C") == ADTFactoryName("lib/k", "A", "B_C") {
		t.Error("A_B.C and A.B_C must produce distinct factory names")
	}
	for _, bad := range []string{"", "make_", "make_T", "make_T_A", "make__A", "make_::A", "make_T::", "makeT::A", "make_T::@q/a", "make_T::A::B"} {
		if _, _, _, ok := ParseADTFactoryName(bad); ok {
			t.Errorf("ParseADTFactoryName(%q) accepted a malformed name", bad)
		}
	}
	if IsADTFactory(GlobalRef{Module: "$builtin", Name: "make_T::A"}) {
		t.Error("a non-$adt ref is not a factory")
	}
}
