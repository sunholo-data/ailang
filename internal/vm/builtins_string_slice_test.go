package vm

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// #2745: a negative end panicked (slice bounds out of range) on both the ASCII
// and the Unicode path, as it did in the evaluator's copy in
// internal/builtins. The clamped result is "", which is also verify's model.
func TestBuiltinStrSlice_NegativeEnd(t *testing.T) {
	tests := []struct {
		input      string
		start, end int64
		want       string
	}{
		{"abc", 0, -1, ""},
		{"abc", 2, -5, ""},
		{"abc", -3, -1, ""},
		{"abc", -1, 2, "ab"},
		{"café", 0, -1, ""},
		{"café", 2, -5, ""},
		{"café", -1, 2, "ca"},
	}
	for _, tt := range tests {
		got, err := builtinStrSlice([]bytecode.Value{
			bytecode.NewString(tt.input), bytecode.NewInt(tt.start), bytecode.NewInt(tt.end),
		})
		if err != nil {
			t.Fatalf("substring(%q, %d, %d): unexpected error: %v", tt.input, tt.start, tt.end, err)
		}
		if s := got.AsString(); s != tt.want {
			t.Errorf("substring(%q, %d, %d) = %q, want %q", tt.input, tt.start, tt.end, s, tt.want)
		}
	}
}
