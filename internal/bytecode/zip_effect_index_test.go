package bytecode

import "testing"

func TestZipEffectBuiltinIndices(t *testing.T) {
	want := []string{
		"__zip_listEntries",
		"__zip_readEntry",
		"__zip_readEntryBytes",
		"__zip_createArchive",
		"__zip_createArchiveWithBytes",
	}
	const base = 51
	if len(EffectBuiltinNames) < base+len(want) {
		t.Fatalf("EffectBuiltinNames len=%d, want at least %d", len(EffectBuiltinNames), base+len(want))
	}
	for i, name := range want {
		if got := EffectBuiltinNames[base+i]; got != name {
			t.Fatalf("EffectBuiltinNames[%d] = %q, want %q", base+i, got, name)
		}
	}
}
