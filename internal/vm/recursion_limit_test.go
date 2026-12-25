package vm

import (
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// The wrapper around a prelude function or a builtin value is no call of the
// program: the evaluator does not count it. Found by the parity gate on
// examples/runnable/string_split.ail (M-VM-SINGLE-ENGINE, Phase 0).
func TestWrapperFramesDoNotCount(t *testing.T) {
	for name, want := range map[string]bool{
		"$prelude.println": true, "$builtin.intToFloat": true, "std/io.println": false, "m.f": false,
	} {
		if got := isWrapper(&bytecode.FuncPrototype{Name: name}); got != want {
			t.Errorf("isWrapper(%s) = %v", name, got)
		}
	}
}

func isRecursionLimit(err error) bool {
	var limit *eval.RecursionLimitError
	return errors.As(err, &limit)
}

// TST-VMDEF-07, unit half: the entry frame is free and callback frames are not
// counted, as on the evaluator. The CLI half is TestStackLimitPureParity.
func TestStackFullCountsWhatTheEvaluatorCounts(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		frames, callbacks, maximum int
		full                       bool
	}{
		{"entry plus limit-1 calls", 50, 0, 50, false},
		{"entry plus limit calls", 51, 0, 50, true},
		{"callback frames are free", 80, 30, 50, false},
		{"callbacks have their own bound", 10_002, 10_001, 50, true},
		{"which a larger limit raises", 10_002, 10_001, 20_000, false},
	} {
		vm := NewVM(bytecode.NewImage())
		vm.MaxStack, vm.callbacks = tc.maximum, tc.callbacks
		vm.Stack = make([]*Frame, tc.frames)
		if got := vm.stackFull(); got != tc.full {
			t.Errorf("%s: stackFull = %v, want %v", tc.name, got, tc.full)
		}
	}
}
