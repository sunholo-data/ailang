package importhint

import (
	"strings"
	"testing"
)

func stdJsonCandidates() []Candidate {
	return []Candidate{
		{Name: "Json", Sig: "type", Kind: "type"},
		{Name: "JNull", Sig: "Json", Kind: "ctor"},
		{Name: "JBool", Sig: "bool -> Json", Kind: "ctor"},
		{Name: "JNumber", Sig: "float -> Json", Kind: "ctor"},
		{Name: "JString", Sig: "string -> Json", Kind: "ctor"},
		{Name: "JArray", Sig: "[Json] -> Json", Kind: "ctor"},
		{Name: "JObject", Sig: "[{key: string, value: Json}] -> Json", Kind: "ctor"},
		{Name: "JInt", Sig: "int -> Json", Kind: "ctor"},
		{Name: "encode", Sig: "Json -> string", Kind: "func"},
		{Name: "decode", Sig: "string -> Result[Json, string]", Kind: "func"},
		{Name: "jn", Sig: "() -> Json", Kind: "func"},
		{Name: "jb", Sig: "bool -> Json", Kind: "func"},
		{Name: "jnum", Sig: "float -> Json", Kind: "func"},
		{Name: "jint", Sig: "int -> Json", Kind: "func"},
		{Name: "js", Sig: "string -> Json", Kind: "func"},
		{Name: "ja", Sig: "[Json] -> Json", Kind: "func"},
		{Name: "jo", Sig: "[{key: string, value: Json}] -> Json", Kind: "func"},
		{Name: "kv", Sig: "(string, Json) -> {key: string, value: Json}", Kind: "func"},
	}
}

func TestIMP010Ranked_AbbreviationBeatsLevenshtein(t *testing.T) {
	oldL, oldS := Locator, SymbolsOf
	defer func() { Locator, SymbolsOf = oldL, oldS }()
	Locator = func(string) []string { return nil }
	SymbolsOf = nil

	hint, ranked := IMP010RankedWithSuggestions("ji", "std/json", stdJsonCandidates())
	if len(ranked) == 0 {
		t.Fatalf("expected ranked suggestions for 'ji', got none (hint=%q)", hint)
	}
	if ranked[0].Name != "jint" {
		t.Fatalf("top suggestion = %q, want 'jint' (ranked=%+v, hint=%q)", ranked[0].Name, ranked, hint)
	}
	if len(ranked) > maxRankedSuggestions {
		t.Fatalf("got %d suggestions, want <= %d: %+v", len(ranked), maxRankedSuggestions, ranked)
	}
	if !strings.HasPrefix(hint, " — did you mean 'jint'?") {
		t.Errorf("hint must keep ' — did you mean 'jint'?' prefix for quickfix, got %q", hint)
	}
	if !strings.Contains(hint, "jint: int -> Json") {
		t.Errorf("hint should show jint's type signature, got %q", hint)
	}
	if !strings.Contains(hint, "also close:") {
		t.Errorf("hint should list close siblings with signatures, got %q", hint)
	}
}

func TestIMP010Ranked_UserModuleWithTypes(t *testing.T) {
	oldL, oldS := Locator, SymbolsOf
	defer func() { Locator, SymbolsOf = oldL, oldS }()
	Locator = func(string) []string { return nil }
	SymbolsOf = nil

	cands := []Candidate{
		{Name: "wobble", Sig: "int -> int", Kind: "func"},
		{Name: "widget", Sig: "int -> int", Kind: "func"},
		{Name: "other", Sig: "string -> string", Kind: "func"},
	}
	hint, ranked := IMP010RankedWithSuggestions("widg", "mylib", cands)
	if len(ranked) != 1 || ranked[0].Name != "widget" {
		t.Fatalf("expected [widget], got %+v (hint=%q)", ranked, hint)
	}
	want := " — did you mean 'widget'? (widget: int -> int)"
	if hint != want {
		t.Errorf("hint = %q, want %q", hint, want)
	}
}

func TestIMP010Ranked_TierOrdering(t *testing.T) {
	oldL, oldS := Locator, SymbolsOf
	defer func() { Locator, SymbolsOf = oldL, oldS }()
	Locator = func(string) []string { return nil }
	SymbolsOf = nil

	t.Run("normalised equality beats abbreviation", func(t *testing.T) {
		cands := []Candidate{
			{Name: "nth_order", Sig: "int -> int", Kind: "func"},
			{Name: "nthOr", Sig: "([a], int, a) -> a", Kind: "func"},
		}
		_, ranked := IMP010RankedWithSuggestions("nth_or", "mylib", cands)
		if len(ranked) == 0 || ranked[0].Name != "nthOr" {
			t.Fatalf("want nthOr first, got %+v", ranked)
		}
	})

	t.Run("export prefix of want beats levenshtein", func(t *testing.T) {
		cands := []Candidate{
			{Name: "flush", Sig: "() -> () ! {IO}", Kind: "func"},
			{Name: "print", Sig: "string -> () ! {IO}", Kind: "func"},
		}
		_, ranked := IMP010RankedWithSuggestions("flushStdout", "std/io", cands)
		if len(ranked) != 1 || ranked[0].Name != "flush" {
			t.Fatalf("want [flush], got %+v", ranked)
		}
	})

	t.Run("levenshtein dist 1 beats dist 2", func(t *testing.T) {
		cands := []Candidate{
			{Name: "axxx", Sig: "int", Kind: "func"},
			{Name: "abxx", Sig: "int", Kind: "func"},
			{Name: "abcx", Sig: "int", Kind: "func"},
		}
		_, ranked := IMP010RankedWithSuggestions("abcd", "mylib", cands)
		if len(ranked) != 2 || ranked[0].Name != "abcx" || ranked[1].Name != "abxx" {
			t.Fatalf("want [abcx, abxx], got %+v", ranked)
		}
	})

	t.Run("cap at 4 suggestions", func(t *testing.T) {
		cands := []Candidate{
			{Name: "foo1", Sig: "int", Kind: "func"},
			{Name: "foo2", Sig: "int", Kind: "func"},
			{Name: "foo3", Sig: "int", Kind: "func"},
			{Name: "foo4", Sig: "int", Kind: "func"},
			{Name: "foo5", Sig: "int", Kind: "func"},
			{Name: "foo6", Sig: "int", Kind: "func"},
		}
		_, ranked := IMP010RankedWithSuggestions("foo", "mylib", cands)
		if len(ranked) != 4 {
			t.Fatalf("want 4 suggestions, got %d: %+v", len(ranked), ranked)
		}
		for i, want := range []string{"foo1", "foo2", "foo3", "foo4"} {
			if ranked[i].Name != want {
				t.Errorf("ranked[%d] = %q, want %q", i, ranked[i].Name, want)
			}
		}
	})

	t.Run("unrelated symbol gets no suggestion", func(t *testing.T) {
		hint, ranked := IMP010RankedWithSuggestions("zzqqxx", "std/json", stdJsonCandidates())
		if hint != "" || len(ranked) != 0 {
			t.Fatalf("expected no suggestion, got hint=%q ranked=%+v", hint, ranked)
		}
	})

	t.Run("disjoint short names get no bogus levenshtein suggestion", func(t *testing.T) {
		cands := []Candidate{
			{Name: "P", Sig: "type", Kind: "type"},
			{Name: "mk", Sig: "int -> P", Kind: "func"},
			{Name: "kv", Sig: "(string, int) -> int", Kind: "func"},
		}
		if hint, ranked := IMP010RankedWithSuggestions("S", "lib/t", cands); hint != "" || len(ranked) != 0 {
			t.Errorf("1-char 'S' should not suggest unrelated 'P'/'mk', got hint=%q ranked=%+v", hint, ranked)
		}
		if hint, ranked := IMP010RankedWithSuggestions("xy", "lib/t", cands); hint != "" || len(ranked) != 0 {
			t.Errorf("disjoint 2-char 'xy' should not suggest 'kv', got hint=%q ranked=%+v", hint, ranked)
		}
	})
}

func TestIMP010Ranked_SingleUntypedBackCompat(t *testing.T) {
	oldL, oldS := Locator, SymbolsOf
	defer func() { Locator, SymbolsOf = oldL, oldS }()
	Locator = func(string) []string { return nil }
	SymbolsOf = func(mod string) []string {
		if mod == "std/io" {
			return []string{"print", "println", "flush"}
		}
		return nil
	}

	got := IMP010("flushStdout", "std/io")
	want := " — did you mean 'flush'? (exported by 'std/io')"
	if got != want {
		t.Errorf("IMP010 = %q, want %q", got, want)
	}
}

func TestIMP010Ranked_Determinism(t *testing.T) {
	oldL, oldS := Locator, SymbolsOf
	defer func() { Locator, SymbolsOf = oldL, oldS }()
	Locator = func(string) []string { return nil }
	SymbolsOf = nil

	orig := stdJsonCandidates()
	reversed := make([]Candidate, len(orig))
	for i := range orig {
		reversed[i] = orig[len(orig)-1-i]
	}

	h1, r1 := IMP010RankedWithSuggestions("ji", "std/json", orig)
	h2, r2 := IMP010RankedWithSuggestions("ji", "std/json", reversed)
	if h1 != h2 {
		t.Fatalf("nondeterministic hint:\n  orig: %q\n  rev:  %q", h1, h2)
	}
	if len(r1) != len(r2) {
		t.Fatalf("nondeterministic ranked len: %d vs %d", len(r1), len(r2))
	}
	for i := range r1 {
		if r1[i] != r2[i] {
			t.Fatalf("nondeterministic ranked[%d]: %+v vs %+v", i, r1[i], r2[i])
		}
	}
}

func TestIMP010Ranked_PrecedencePreserved(t *testing.T) {
	oldL, oldS := Locator, SymbolsOf
	defer func() { Locator, SymbolsOf = oldL, oldS }()
	Locator = func(sym string) []string {
		if sym == "println" {
			return []string{"std/io"}
		}
		return nil
	}
	SymbolsOf = nil

	hint, ranked := IMP010RankedWithSuggestions("show", "std/json", stdJsonCandidates())
	if !strings.Contains(hint, "builtin") || len(ranked) != 0 {
		t.Errorf("auto-imported builtin must take precedence, got hint=%q ranked=%+v", hint, ranked)
	}

	hint, ranked = IMP010RankedWithSuggestions("println", "std/json", stdJsonCandidates())
	if !strings.Contains(hint, "std/io") || len(ranked) != 0 {
		t.Errorf("wrong-module locator must take precedence, got hint=%q ranked=%+v", hint, ranked)
	}
}
