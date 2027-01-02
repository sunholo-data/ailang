package eval

import (
	"errors"
	"sync/atomic"
)

// ErrStopped is the error of a run that a Stop ended. It says nothing about the
// program: the host asked for it.
var ErrStopped = errors.New("the evaluation was stopped from outside")

// Stop lets a host end a program that is running, from another goroutine. The
// evaluator (SetStop) and the bytecode VM (VM.Stop) look at it at every call of
// a function of the program. AILANG has no loops, so a program that does not
// end makes calls without end. A Go built-in is not interrupted: the run ends at
// the next call after it.
//
// A nil Stop never stops anything. A Stop that has been asked stays so; use a
// new one for the next run.
type Stop struct{ asked atomic.Bool }

// Ask makes the runs that look at s end with ErrStopped.
func (s *Stop) Ask() { s.asked.Store(true) }

// SetStop makes e, and the evaluators forked from it, end when s is asked to.
func (e *CoreEvaluator) SetStop(s *Stop) { e.stop = s }

// Err returns ErrStopped after Ask, and else nil.
func (s *Stop) Err() error {
	if s == nil || !s.asked.Load() {
		return nil
	}
	return ErrStopped
}
