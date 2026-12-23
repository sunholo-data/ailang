package vm

import (
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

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
