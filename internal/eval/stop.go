package eval

import (
	"errors"
	"sync/atomic"
)

// ErrStopped is the error of a program that its host stopped, on either engine.
// It says nothing about the program.
var ErrStopped = errors.New("the evaluation was stopped before it ended")

// SetStop lets a host end the evaluation from another goroutine: once stop is
// true, the next function call fails with ErrStopped. AILANG has no loops, so a
// program that runs on and on makes calls. A single call of a built-in is not
// interrupted, but the functions that it calls back are. nil, the default, means
// that nothing stops the evaluation. Forks made afterwards share stop.
func (e *CoreEvaluator) SetStop(stop *atomic.Bool) { e.stop = stop }

func (e *CoreEvaluator) stopped() bool { return e.stop != nil && e.stop.Load() }
