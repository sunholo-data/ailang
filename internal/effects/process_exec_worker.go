//go:build !js

package effects

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sunholo-data/ailang/internal/proctree"
	"github.com/sunholo-data/ailang/internal/runlife"
)

// syncExecWorker registers an in-flight synchronous Process.exec / execWith
// child with the execution WorkerOwner so host shutdown (SIGTERM/SIGINT or
// inherited owner stop) terminates and joins the child instead of orphaning it.
type syncExecWorker struct {
	cmd          *exec.Cmd
	cancel       context.CancelFunc
	lifetime     *runlife.Child
	done         chan struct{}
	once         sync.Once
	mu           sync.Mutex
	waitErr      error
	stopErr      error
	receiptErr   error
	stopDeadline time.Time
	killOnce     sync.Once
	killErr      error
	forceKillFn  func(int) error
	timedOut     atomic.Bool
}

// MarkTimedOut records that execCtx's deadline triggered cmd.Cancel for this worker.
func (w *syncExecWorker) MarkTimedOut() { w.timedOut.Store(true) }

// TimedOut reports whether execCtx's deadline triggered cmd.Cancel for this worker.
func (w *syncExecWorker) TimedOut() bool { return w.timedOut.Load() }

func newSyncExecWorker(cmd *exec.Cmd, cancel context.CancelFunc, lifetime *runlife.Child) *syncExecWorker {
	return &syncExecWorker{
		cmd:      cmd,
		cancel:   cancel,
		lifetime: lifetime,
		done:     make(chan struct{}),
	}
}

func (w *syncExecWorker) forceKill() error {
	w.killOnce.Do(func() {
		if w.cmd == nil || w.cmd.Process == nil {
			return
		}
		pid := w.cmd.Process.Pid
		if w.forceKillFn != nil {
			w.killErr = w.forceKillFn(pid)
			return
		}
		if !WorkerCancellationSupported() {
			w.killErr = w.cmd.Process.Kill()
			if errors.Is(w.killErr, os.ErrProcessDone) {
				w.killErr = nil
			}
			return
		}
		if proctree.InOwnerGroup() {
			w.killErr = proctree.KillProcess(pid)
			return
		}
		w.killErr = proctree.KillGroup(pid)
	})
	return w.killErr
}

// RequestStop terminates the in-flight exec child using the default shutdown
// timeout. Repeated calls share one termination attempt.
func (w *syncExecWorker) RequestStop() error {
	bounded, cancel := context.WithTimeout(context.Background(), WorkerShutdownTimeout)
	defer cancel()
	return w.RequestStopContext(bounded)
}

// RequestStopContext terminates the in-flight exec child within deadline.
// Same-runtime children receive a cooperative runlife stop request first (with
// scope-selected forceKill as fallback); arbitrary commands are force-killed
// and their execCtx is cancelled immediately.
func (w *syncExecWorker) RequestStopContext(deadline context.Context) error {
	w.once.Do(func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		select {
		case <-w.done:
			return
		default:
		}
		w.stopDeadline, _ = deadline.Deadline()
		if w.lifetime != nil {
			w.lifetime.RequestStop(deadline, w.forceKill)
		} else {
			w.stopErr = w.forceKill()
			w.cancel()
		}
	})
	w.mu.Lock()
	defer w.mu.Unlock()
	return immediateWorkerStopError(w.stopErr)
}

// waitLoop is the sole waiter for w.cmd.Wait() and any inherited runlife receipt.
func (w *syncExecWorker) waitLoop() {
	err := w.cmd.Wait()
	var receiptErr error
	if w.lifetime != nil {
		w.lifetime.AfterWait()
		rctx, rcancel := w.receiptContext()
		receiptErr = w.lifetime.Join(rctx)
		rcancel()
		w.lifetime.Abort()
	}
	w.mu.Lock()
	w.waitErr = err
	w.receiptErr = receiptErr
	close(w.done)
	w.mu.Unlock()
}

// WaitErr returns the error from cmd.Wait(). Call only after <-w.Done().
func (w *syncExecWorker) WaitErr() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.waitErr
}

// Join waits for cmd.Wait() and any runlife receipt to finish, bounded by ctx.
func (w *syncExecWorker) Join(ctx context.Context) error {
	select {
	case <-w.done:
		if err := ctx.Err(); err != nil {
			return err
		}
		w.mu.Lock()
		stopErr := w.stopErr
		receiptErr := w.receiptErr
		w.mu.Unlock()
		var resolvedStop error
		if stopErr != nil && w.cmd != nil && w.cmd.Process != nil {
			if proctree.InOwnerGroup() {
				resolvedStop = stopErr
			} else {
				resolvedStop = proctree.ResolveGroupError(w.cmd.Process.Pid, stopErr)
			}
		}
		return errors.Join(resolvedStop, receiptErr)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *syncExecWorker) Done() <-chan struct{} { return w.done }

func (w *syncExecWorker) StdinClosing() bool { return false }

func (w *syncExecWorker) receiptContext() (context.Context, context.CancelFunc) {
	w.mu.Lock()
	deadline := w.stopDeadline
	w.mu.Unlock()
	if !deadline.IsZero() {
		return context.WithDeadline(context.Background(), deadline)
	}
	return context.WithTimeout(context.Background(), WorkerShutdownTimeout)
}

var _ OwnedWorker = (*syncExecWorker)(nil)
