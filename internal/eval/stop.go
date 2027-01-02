package eval

import (
	"errors"
	"sync/atomic"
)

// ErrStopped is the error of an evaluation that was asked to end with a Stop.
var ErrStopped = errors.New("the evaluation was stopped")

// Stop asks a running evaluation to end. Both engines look at it whenever they
// enter a function of the program. AILANG has no loop but recursion, so an
// evaluation that does not end by itself always gets there. A built-in that is
// running is not interrupted: the evaluation ends at the next call after it.
//
// A nil Stop never asks.
type Stop struct{ asked atomic.Bool }

// Ask may be called from any goroutine, and more than once.
func (s *Stop) Ask() { s.asked.Store(true) }

// Err is ErrStopped once Ask has been called, and nil before.
func (s *Stop) Err() error {
	if s != nil && s.asked.Load() {
		return ErrStopped
	}
	return nil
}

// SetStop makes evaluations of e, and of its later forks, end when s asks.
func (e *CoreEvaluator) SetStop(s *Stop) { e.stop = s }
