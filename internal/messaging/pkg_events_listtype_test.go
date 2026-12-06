package messaging

import "testing"

// The type checker still has two representations of a list type: TApp("list", T),
// printed list[T], and the deprecated TList, printed [T], which a list literal
// still produces. An export's signature line takes whichever its body's type
// ended up as, so the same declared `-> [int]` reads `list[int]` with a stub or
// std/list body and `[int]` with a literal body. Comparing the lines as text
// made filling in a body a breaking change: the swarm pilot refused it as
// class C in three runs (2026-12-06; Haiku, Sonnet and Luna). Signatures are
// compared with both spellings read as one type.
//
// Red mutation (measured): drop the canonicalisation in classifyChange; the
// "spelling only" rows read C.
func TestClassifyChange_ListSpellings(t *testing.T) {
	const mark = SignatureContractsMarker
	set := func(lines ...string) PackageVersionInfo { return PackageVersionInfo{Signatures: append(lines, mark)} }
	tests := []struct {
		name     string
		old, new PackageVersionInfo
		want     string
	}{
		{"spelling only, return", set("m:func:f:(list[int])->list[int]:"), set("m:func:f:(list[int])->[int]:"), "A"},
		{"spelling only, nested", set("m:func:f:([[int]])->int:"), set("m:func:f:(list[list[int]])->int:"), "A"},
		{"spelling only, in a record", set("m:func:f:({xs: [string]})->int:"), set("m:func:f:({xs: list[string]})->int:"), "A"},
		{"spelling change plus an addition", set("m:func:f:(int)->[int]:"), set("m:func:f:(int)->list[int]:", "m:func:g:(int)->int:"), "B"},
		{"element type really changed", set("m:func:f:(int)->[int]:"), set("m:func:f:(int)->list[string]:"), "C"},
		{"a constructor application is not a list", set("m:func:f:(Map[string\\, int])->int:"), set("m:func:f:(Maplist[string\\, int])->int:"), "C"},
		{"contract text with a list literal", set("m:func:f:(int)->[int]:", "m:contract:f:ensures (result != [])"),
			set("m:func:f:(int)->list[int]:", "m:contract:f:ensures (result != [])"), "A"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyChange(tc.old, tc.new); got != tc.want {
				t.Errorf("classifyChange = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCanonicalSignature(t *testing.T) {
	for in, want := range map[string]string{
		"m:func:f:([int])->[[string]]:":          "m:func:f:(list[int])->list[list[string]]:",
		"m:func:f:(list[int])->Map[a\\, b]:":     "m:func:f:(list[int])->Map[a\\, b]:",
		"m:func:f:(Option[[int]])->int:":         "m:func:f:(Option[list[int]])->int:",
		"m:func:f:({xs: [int]\\, n: int})->(): ": "m:func:f:({xs: list[int]\\, n: int})->(): ",
	} {
		if got := CanonicalSignature(in); got != want {
			t.Errorf("CanonicalSignature(%q) = %q, want %q", in, got, want)
		}
	}
}
