package testing

import (
	"fmt"
	"time"
)

// withTimeout runs f and returns its result, or ok = false when f has not
// returned within limit (0 = no limit).
//
// It does not stop f (eval.Stop would, see ContractExerciser), so after a timeout
// f is still running and still owns the executor. The caller must not touch the executor
// again, and must end the run: the process exit is what stops f.
func withTimeout[T any](limit time.Duration, f func() T) (res T, ok bool) {
	if limit <= 0 {
		return f(), true
	}
	done := make(chan T, 1)
	go func() { done <- f() }()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case res = <-done:
		return res, true
	case <-timer.C:
		return res, false
	}
}

func timeoutMessage(limit time.Duration, notRun int) string {
	msg := fmt.Sprintf("timed out after %v (--timeout); the run stops here", limit)
	if notRun > 0 {
		msg += fmt.Sprintf(", with %d more of this file not run", notRun)
	}
	return msg
}
