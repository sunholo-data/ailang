package eval_harness

import (
	"context"
	"testing"
)

func TestAILANGRunner_EmptyCodeFailsCompilation(t *testing.T) {
	r := NewAILANGRunnerWithTask(context.Background(), "ailang", nil, "", nil)
	for _, empty := range []string{"", "   \n\t  "} {
		res, err := r.Run(empty, 0)
		if err != nil {
			t.Fatalf("Run(%q) unexpected error: %v", empty, err)
		}
		if res.CompileOk {
			t.Errorf("Run(%q) CompileOk = true, want false (Field Note 31)", empty)
		}
		if res.RuntimeOk {
			t.Errorf("Run(%q) RuntimeOk = true, want false", empty)
		}
		if res.ExitCode == 0 {
			t.Errorf("Run(%q) ExitCode = 0, want non-zero", empty)
		}
	}
}
