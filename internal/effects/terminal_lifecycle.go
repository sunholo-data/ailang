package effects

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// Signals belong to the process: restore every active native device before any
// host termination hook runs, even when embedded contexts use separate TTYs.
var activeTerminalSessions = struct {
	sync.Mutex
	sessions map[*terminalSession]struct{}
}{sessions: make(map[*terminalSession]struct{})}

func registerTerminalSession(session *terminalSession) {
	activeTerminalSessions.Lock()
	activeTerminalSessions.sessions[session] = struct{}{}
	activeTerminalSessions.Unlock()
}
func unregisterTerminalSession(session *terminalSession) {
	activeTerminalSessions.Lock()
	delete(activeTerminalSessions.sessions, session)
	activeTerminalSessions.Unlock()
}
func restoreActiveTerminals() error {
	activeTerminalSessions.Lock()
	sessions := make([]*terminalSession, 0, len(activeTerminalSessions.sessions))
	for session := range activeTerminalSessions.sessions {
		sessions = append(sessions, session)
	}
	activeTerminalSessions.Unlock()
	var failures []error
	for _, session := range sessions {
		if err := session.close(); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// offerInterruptToActiveSessions delivers SIGINT as an Interrupted event to any
// active native terminal session with a readEvent call currently in flight
// (#2734). It is lock-free with respect to session.mu so the signal goroutine
// never blocks behind a poll slice. At most one SIGINT is offered per session;
// a second SIGINT (or a SIGINT with no in-flight reader) returns false so the
// caller escalates to restore + exit 130.
func offerInterruptToActiveSessions() bool {
	activeTerminalSessions.Lock()
	var offered bool
	for session := range activeTerminalSessions.sessions {
		if session.readEventInFlight.Load() > 0 && session.interruptOffered.CompareAndSwap(false, true) {
			session.interrupted.Store(true)
			offered = true
		}
	}
	activeTerminalSessions.Unlock()
	return offered
}

// HandleWorkerSignal restores native terminals before bounded owned-worker
// shutdown. It never waits for the application evaluator to return.
func (ctx *EffContext) HandleWorkerSignal(code int) {
	if err := restoreActiveTerminals(); err != nil {
		fmt.Fprintf(os.Stderr, "terminal cleanup: %v\n", err)
	}
	if err := ctx.CloseWorkers(); err != nil {
		fmt.Fprintf(os.Stderr, "worker cleanup: %v\n", err)
	}
	if ctx.TerminalSignalExit != nil {
		ctx.TerminalSignalExit(code)
	}
}

// InstallWorkerSignalHandler is an explicit process-host operation. Embedders
// do not call it implicitly. The CLI uses one subscription for native terminal
// and non-TTY executions, so a blocked input/AI call cannot bypass shutdown.
func (ctx *EffContext) InstallWorkerSignalHandler(exit func(int)) func() {
	if exit == nil {
		return func() {}
	}
	steps := &stepInterrupts{active: make(map[context.Context]context.CancelFunc)}
	ctx.stepSignals = steps
	ctx.TerminalSignalManaged = true
	ctx.TerminalSignalExit = exit
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			var received os.Signal
			select {
			case received = <-signals:
			case <-stop:
				select {
				case received = <-signals:
				default:
					return
				}
			}
			if received != syscall.SIGTERM && offerInterruptToActiveSessions() {
				continue
			}
			code := 130
			if received == syscall.SIGTERM {
				code = 143
			}
			// Give a cancelled provider step time to return Err(Cancelled)
			// and let the program finish its summary. A second signal or a
			// provider ignoring cancellation must not block worker shutdown.
			if steps.interrupt() {
				if err := restoreActiveTerminals(); err != nil {
					fmt.Fprintf(os.Stderr, "terminal cleanup: %v\n", err)
				}
				timer := time.NewTimer(2 * time.Second)
				select {
				case <-stop:
				case <-signals:
				case <-timer.C:
				}
				timer.Stop()
			}
			ctx.HandleWorkerSignal(code)
			return
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { signal.Stop(signals); close(stop); <-done }) }
}

// ShutdownWorkersContext is the CLI inherited-lifetime cleanup hook. Restore
// native terminal state even when a blocked evaluator cannot unwind its defers.
func (ctx *EffContext) ShutdownWorkersContext(deadline context.Context) error {
	return errors.Join(restoreActiveTerminals(), ctx.CloseWorkersContext(deadline), ctx.FlushIO())
}
