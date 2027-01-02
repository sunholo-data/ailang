//go:build !js

package effects

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/sunholo-data/ailang/internal/proctree"
	"github.com/sunholo-data/ailang/internal/runlife"
)

// processReadMode selects how processSource reads subprocess stdout.
type processReadMode int

const (
	// readFixedChunk uses io.ReadFull to emit deterministic chunkSize-byte
	// SourceBytes frames (used by asyncExecProcess for binary/PCM streams).
	readFixedChunk processReadMode = iota
	// readAvailable delivers bytes immediately on each OS pipe Read up to
	// maxChunkSize without waiting to fill the buffer (asyncExecProcessStream).
	readAvailable
	// readLines uses bufio.Scanner to emit one SourceText event per newline-
	// terminated line (trailing \r\n or \n stripped), capped at maxLineBytes
	// (asyncExecProcessLines).
	readLines
)

// processSource owns its child process group, stdout pipe and reader. Selection
// borrows the source; only cancellation or the execution owner stops it.
type processSource struct {
	name         string
	priority     int
	ch           chan streamEvent
	done         chan struct{} // delivery/read cancellation, not completion
	completed    chan struct{}
	readerDone   chan struct{}
	once         sync.Once
	groupOnce    sync.Once
	killGroup    func(int) error
	cmd          *exec.Cmd
	stdout       *os.File
	cancel       context.CancelFunc
	mu           sync.Mutex
	stopErr      error
	joinErr      error
	lifetime     *runlife.Child
	stopDeadline time.Time
}

// NewProcessSource starts one owned process group and one Wait goroutine.
// A private pipe keeps Wait from closing stdout before its final bytes drain.
func NewProcessSource(parentCtx context.Context, cmdPath string, args []string, name string, priority int, chunkSize int) (EventSource, error) {
	return newProcessSource(parentCtx, cmdPath, args, name, priority, readFixedChunk, chunkSize, nil, proctree.KillGroup)
}

// NewProcessLineSource starts an owned process group whose stdout is delivered
// line-by-line as SourceText events (capped at maxLineBytes per line), followed
// by ProcessExited.
func NewProcessLineSource(parentCtx context.Context, cmdPath string, args []string, name string, priority int, maxLineBytes int) (EventSource, error) {
	return newProcessSource(parentCtx, cmdPath, args, name, priority, readLines, maxLineBytes, nil, proctree.KillGroup)
}

// NewProcessStreamSource starts an owned process group whose stdout is
// delivered immediately as OS pipe reads return (up to maxChunkSize bytes per
// SourceBytes event), followed by ProcessExited.
func NewProcessStreamSource(parentCtx context.Context, cmdPath string, args []string, name string, priority int, maxChunkSize int) (EventSource, error) {
	return newProcessSource(parentCtx, cmdPath, args, name, priority, readAvailable, maxChunkSize, nil, proctree.KillGroup)
}

func newProcessSource(parentCtx context.Context, cmdPath string, args []string, name string, priority int, mode processReadMode, chunkSize int, env []string, killGroup func(int) error) (EventSource, error) {
	if chunkSize <= 0 {
		return nil, fmt.Errorf("chunkSize must be positive, got %d", chunkSize)
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	stdout, childStdout, err := os.Pipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	cmd := exec.CommandContext(ctx, cmdPath, args...)
	cmd.Env = env
	proctree.Configure(cmd)
	ps := &processSource{
		name: name, priority: priority, ch: make(chan streamEvent, 100),
		done: make(chan struct{}), completed: make(chan struct{}), readerDone: make(chan struct{}),
		cmd: cmd, stdout: stdout, cancel: cancel, killGroup: killGroup,
	}
	lifetime, err := runlife.Prepare(cmd, nil)
	if err != nil {
		stdout.Close()
		childStdout.Close()
		cancel()
		return nil, fmt.Errorf("prepare runtime lifetime: %w", err)
	}
	ps.lifetime = lifetime
	cmd.Stdout = childStdout
	cmd.Cancel = ps.RequestStop // raw termination errors remain owned until checked Join
	if err := cmd.Start(); err != nil {
		if lifetime != nil {
			lifetime.Abort()
		}
		_ = stdout.Close()
		_ = childStdout.Close()
		cancel()
		return nil, fmt.Errorf("start process: %w", err)
	}
	if lifetime != nil {
		lifetime.AfterStart()
	}
	_ = childStdout.Close() // only child writers now keep the reader open
	go ps.readLoop(mode, chunkSize)
	go ps.waitLoop()
	return ps, nil
}

func (ps *processSource) Name() string               { return ps.name }
func (ps *processSource) Priority() int              { return ps.priority }
func (ps *processSource) Events() <-chan streamEvent { return ps.ch }
func (ps *processSource) Done() <-chan struct{}      { return ps.completed }
func (ps *processSource) StdinClosing() bool         { return false }

// RequestStop interrupts pipe reads and blocked delivery. Group termination
// has one shared attempt, so natural completion cannot trigger later signals.
func (ps *processSource) RequestStop() error {
	bounded, cancel := context.WithTimeout(context.Background(), WorkerShutdownTimeout)
	defer cancel()
	return ps.RequestStopContext(bounded)
}

func (ps *processSource) RequestStopContext(deadline context.Context) error {
	ps.once.Do(func() {
		close(ps.done)
		ps.mu.Lock()
		ps.stopDeadline, _ = deadline.Deadline()
		ps.mu.Unlock()
		if ps.lifetime != nil {
			ps.lifetime.RequestStop(deadline, func() error { ps.finishGroup(false); ps.mu.Lock(); defer ps.mu.Unlock(); return ps.stopErr })
		} else {
			ps.finishGroup(false)
			ps.cancel()
		}
		if ps.lifetime == nil {
			_ = ps.stdout.Close()
		}
	})
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return immediateWorkerStopError(ps.stopErr)
}

// finishGroup performs one checked termination attempt shared by context
// cancellation, explicit cancellation and natural leader completion.
func (ps *processSource) finishGroup(natural bool) {
	ps.groupOnce.Do(func() {
		var err error
		if WorkerCancellationSupported() {
			err = ps.killGroup(ps.cmd.Process.Pid)
		} else if !natural {
			err = ps.cmd.Process.Kill()
			if errors.Is(err, os.ErrProcessDone) {
				err = nil
			}
		}
		ps.mu.Lock()
		ps.stopErr = err
		ps.mu.Unlock()
	})
}

// Join succeeds only after the direct child is reaped and the reader has joined.
func (ps *processSource) Join(ctx context.Context) error {
	select {
	case <-ps.completed:
		if err := ctx.Err(); err != nil {
			return err
		}
		ps.mu.Lock()
		defer ps.mu.Unlock()
		return errors.Join(proctree.ResolveGroupError(ps.cmd.Process.Pid, ps.stopErr), ps.joinErr)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close follows EventSource's signal-only contract. The execution supervisor
// and public cancellation operation perform the checked, deadline-bound join.
func (ps *processSource) Close() { _ = ps.RequestStop() }

func (ps *processSource) waitLoop() {
	err := ps.cmd.Wait() // exactly one owner, including natural EOF
	if ps.lifetime != nil {
		ps.lifetime.AfterWait()
		ctx, cancel := ps.receiptContext()
		receiptErr := ps.lifetime.Join(ctx)
		cancel()
		ps.mu.Lock()
		ps.joinErr = errors.Join(ps.joinErr, receiptErr)
		ps.mu.Unlock()
	}
	// Finish inherited descendants before publishing completion, sharing the
	// checked attempt so explicit cancellation never causes a second signal.
	ps.finishGroup(true)
	ps.mu.Lock()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) && !errors.Is(err, context.Canceled) {
		ps.joinErr = errors.Join(ps.joinErr, err)
	}
	ps.mu.Unlock()
	if ps.lifetime != nil {
		select {
		case <-ps.readerDone:
		case <-ps.done:
			// Keep registered runtime output readable until its sole Wait
			// finishes. Closing it during cleanup could SIGPIPE the child
			// before its private receipt. After Wait, close to bound drain
			// even when a detached process retained an output descriptor.
			_ = ps.stdout.Close()
			<-ps.readerDone
		}
	} else {
		<-ps.readerDone
	}
	// Emit ProcessExited strictly after all stdout events have been enqueued
	// by readLoop, unless cancelled via RequestStop/shutdown, then close ps.ch.
	select {
	case <-ps.done:
	default:
		evt := streamEvent{kind: "process_exited", sourceName: ps.name, code: processExitCode(err)}
		select {
		case ps.ch <- evt:
		case <-ps.done:
		}
	}
	close(ps.ch)
	ps.cancel()
	if ps.lifetime != nil {
		ps.lifetime.Abort()
	}
	close(ps.completed)
}

// processExitCode extracts the exit status from exec.Cmd.Wait:
// 0 on nil, exit code (>= 0) on normal exit, -int(sig) (< 0) on POSIX signal.
func processExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return -int(ws.Signal())
		}
		return exitErr.ExitCode()
	}
	return -1
}

func (ps *processSource) readLoop(mode processReadMode, chunkSize int) {
	defer close(ps.readerDone)
	defer ps.stdout.Close()
	if mode == readLines {
		ps.readLinesLoop(chunkSize)
		return
	}
	buf := make([]byte, chunkSize)
	draining := false
	for {
		select {
		case <-ps.done:
			if ps.lifetime == nil {
				return
			}
			draining = true
		default:
		}
		var n int
		var err error
		if mode == readAvailable {
			n, err = ps.stdout.Read(buf)
		} else {
			n, err = io.ReadFull(ps.stdout, buf)
		}
		if n > 0 && !draining {
			chunk := append([]byte(nil), buf[:n]...)
			evt := streamEvent{kind: "source_bytes", sourceName: ps.name, data: chunk}
			select {
			case ps.ch <- evt:
			case <-ps.done:
				if ps.lifetime == nil {
					return
				}
				draining = true
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				select {
				case <-ps.done:
				default:
					ps.mu.Lock()
					ps.joinErr = errors.Join(ps.joinErr, fmt.Errorf("worker stdout read: %w", err))
					ps.mu.Unlock()
				}
			}
			return
		}
	}
}

func (ps *processSource) readLinesLoop(maxLineBytes int) {
	scanner := bufio.NewScanner(ps.stdout)
	initCap := 64 * 1024
	if maxLineBytes < initCap {
		initCap = maxLineBytes
	}
	scanner.Buffer(make([]byte, 0, initCap), maxLineBytes)
	draining := false
	for scanner.Scan() {
		if !draining {
			select {
			case <-ps.done:
				if ps.lifetime == nil {
					return
				}
				draining = true
			default:
			}
		}
		if !draining {
			evt := streamEvent{kind: "source_text", sourceName: ps.name, text: scanner.Text()}
			select {
			case ps.ch <- evt:
			case <-ps.done:
				if ps.lifetime == nil {
					return
				}
				draining = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		select {
		case <-ps.done:
		default:
			ps.mu.Lock()
			ps.joinErr = errors.Join(ps.joinErr, fmt.Errorf("worker stdout read: %w", err))
			ps.mu.Unlock()
		}
	}
}

func (ps *processSource) receiptContext() (context.Context, context.CancelFunc) {
	ps.mu.Lock()
	deadline := ps.stopDeadline
	ps.mu.Unlock()
	if !deadline.IsZero() {
		return context.WithDeadline(context.Background(), deadline)
	}
	return context.WithTimeout(context.Background(), WorkerShutdownTimeout)
}
