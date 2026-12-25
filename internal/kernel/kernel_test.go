package kernel

import (
	"bytes"
	"testing"
)

// TestImports is TST-KERNEL-09: what compiled code can reach. A new name here
// must be a pure function of its arguments.
func TestImports(t *testing.T) {
	allowed := map[string]bool{
		"poll": true, "toInt": true, "round": true, "exp": true, "log": true, "log10": true,
		"tanh": true, "sin": true, "cos": true, "tan": true, "atan": true,
	}
	for _, h := range hostFuncs {
		if !allowed[h.name] {
			t.Errorf("compiled code can call %q", h.name)
		}
	}
	if n := bytes.Count(encode(nil, 1), []byte("\x04host")); n != len(allowed) {
		t.Errorf("a module has %d imports, want %d", n, len(allowed))
	}
}
