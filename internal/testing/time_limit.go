package testing

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

// timeLimit ends what an executor runs, on either engine, when it takes too long.
// The evaluation itself stops, with eval.ErrStopped: nothing goes on in the
// background. A nil *timeLimit is no limit.
type timeLimit struct {
	after time.Duration
	stop  atomic.Bool
}

// start begins to count, until end is called. One count must end before the next
// starts.
func (l *timeLimit) start() (end func()) {
	if l == nil {
		return func() {}
	}
	fired := make(chan struct{})
	timer := time.AfterFunc(l.after, func() {
		l.stop.Store(true)
		close(fired)
	})
	return func() {
		if !timer.Stop() {
			<-fired // or it could stop the next count
		}
		l.stop.Store(false)
	}
}

// flag is what the engines look at.
func (l *timeLimit) flag() *atomic.Bool {
	if l == nil {
		return nil
	}
	return &l.stop
}

// errLoadStopped is the error of a module whose top-level values took too long.
var errLoadStopped = fmt.Errorf("computing the top-level values: %w", eval.ErrStopped)
