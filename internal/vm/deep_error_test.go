package vm

import (
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// A recursion-limit error crosses every callback frame below it. Wrapping it
// at each one and searching the growing chain took 27 s at 120,000 calls.
func TestRecursionLimitIsWrappedOnce(t *testing.T) {
	vm := &VM{}
	frame := &Frame{Proto: &bytecode.FuncPrototype{Name: "down"}}
	limit := &eval.RecursionLimitError{Limit: 10}
	first := vm.errWrap(frame, "", limit, 0)
	if again := vm.errWrap(frame, "CALL: ", first, 0); again != first {
		t.Errorf("wrapped a second time: %v", again)
	}
	var got *eval.RecursionLimitError
	if !errors.As(first, &got) || first.Error() != limit.Error() {
		t.Errorf("error = %q, want %q", first.Error(), limit.Error())
	}
	other := vm.errWrap(frame, "", errors.New("boom"), 0)
	if again := vm.errWrap(frame, "", other, 0); again == other {
		t.Error("an ordinary error lost the frame around it")
	}
}
