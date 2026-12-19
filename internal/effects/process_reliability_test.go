//go:build !js

package effects

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/proctree"
)

// Regression tests for the Process reliability P1 cluster:
//   - #1878: Preserve captured stdout/stderr on Timeout, AbnormalExit, and
//            over-limit completed commands (Ok with truncated=true).
//   - #1879: Clean exit with held pipe (exec.ErrWaitDelay) returns Ok with
//            real exit code and truncated=true instead of SpawnFailed.
//   - #1880: Pre-start vs post-start classification (Start/Wait split).
//   - #2034: Host shutdown reaches in-flight synchronous exec children via
//            WorkerOwner admission, process-group kill, and runlife receipts.

func TestProcessExec_TimeoutPreservesPartialOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh test requires unix")
	}
	ctx := newProcessCtx()
	ctx.Process.Timeout = 350 * time.Millisecond

	args := []eval.Value{
		&eval.StringValue{Value: "sh"},
		&eval.ListValue{Elements: []eval.Value{
			&eval.StringValue{Value: "-c"},
			&eval.StringValue{Value: "echo PARTIAL_OUT; echo PARTIAL_ERR >&2; sleep 30"},
		}},
	}

	result, err := Call(ctx, "Process", "exec", args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctor, fields := unwrapErr(t, result)
	if ctor != "Timeout" {
		t.Fatalf("error constructor = %q, want Timeout", ctor)
	}
	if len(fields) != 3 {
		t.Fatalf("Timeout expected 3 fields (ms, stdout, stderr), got %d", len(fields))
	}
	ms := fields[0].(*eval.IntValue).Value
	stdout := string(fields[1].(*eval.BytesValue).Value)
	stderr := string(fields[2].(*eval.BytesValue).Value)
	if ms <= 0 {
		t.Errorf("Timeout duration_ms = %d, want > 0", ms)
	}
	if !strings.Contains(stdout, "PARTIAL_OUT\n") {
		t.Errorf("Timeout stdout = %q, want to contain %q", stdout, "PARTIAL_OUT\n")
	}
	if !strings.Contains(stderr, "PARTIAL_ERR\n") {
		t.Errorf("Timeout stderr = %q, want to contain %q", stderr, "PARTIAL_ERR\n")
	}
}

func TestProcessExec_OutputLimitCompletedReturnsOkTruncated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh test requires unix")
	}

	t.Run("exit 0 over limit returns Ok with truncated=true and prefix", func(t *testing.T) {
		ctx := newProcessCtx()
		ctx.Process.MaxOutput = 16

		result, err := Call(ctx, "Process", "exec", []eval.Value{
			&eval.StringValue{Value: "sh"},
			&eval.ListValue{Elements: []eval.Value{
				&eval.StringValue{Value: "-c"},
				&eval.StringValue{Value: "printf '0123456789abcdefghijklmnopqrstuvwxyz'"},
			}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		rec := unwrapOk(t, result)
		if got := rec.Fields["exitCode"].(*eval.IntValue).Value; got != 0 {
			t.Errorf("exitCode = %d, want 0", got)
		}
		if got := rec.Fields["truncated"].(*eval.BoolValue).Value; !got {
			t.Error("truncated = false, want true")
		}
		if got := string(rec.Fields["stdout"].(*eval.BytesValue).Value); got != "0123456789abcdef" {
			t.Errorf("stdout = %q, want %q", got, "0123456789abcdef")
		}
	})

	t.Run("non-zero exit over limit preserves exit code and truncated=true", func(t *testing.T) {
		ctx := newProcessCtx()
		ctx.Process.MaxOutput = 10

		result, err := Call(ctx, "Process", "exec", []eval.Value{
			&eval.StringValue{Value: "sh"},
			&eval.ListValue{Elements: []eval.Value{
				&eval.StringValue{Value: "-c"},
				&eval.StringValue{Value: "printf '0123456789extra'; exit 7"},
			}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		rec := unwrapOk(t, result)
		if got := rec.Fields["exitCode"].(*eval.IntValue).Value; got != 7 {
			t.Errorf("exitCode = %d, want 7", got)
		}
		if got := rec.Fields["truncated"].(*eval.BoolValue).Value; !got {
			t.Error("truncated = false, want true")
		}
		if got := string(rec.Fields["stdout"].(*eval.BytesValue).Value); got != "0123456789" {
			t.Errorf("stdout = %q, want %q", got, "0123456789")
		}
	})

	t.Run("shared stdout+stderr budget caps combined bytes", func(t *testing.T) {
		ctx := newProcessCtx()
		ctx.Process.MaxOutput = 12

		result, err := Call(ctx, "Process", "exec", []eval.Value{
			&eval.StringValue{Value: "sh"},
			&eval.ListValue{Elements: []eval.Value{
				&eval.StringValue{Value: "-c"},
				&eval.StringValue{Value: "printf '12345678'; printf 'abcdefgh' >&2"},
			}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		rec := unwrapOk(t, result)
		stdout := rec.Fields["stdout"].(*eval.BytesValue).Value
		stderr := rec.Fields["stderr"].(*eval.BytesValue).Value
		if got := rec.Fields["truncated"].(*eval.BoolValue).Value; !got {
			t.Error("truncated = false, want true")
		}
		if total := len(stdout) + len(stderr); total > 12 {
			t.Errorf("stdout(%d)+stderr(%d) = %d bytes, want <= 12", len(stdout), len(stderr), total)
		}
	})
}

func TestProcessExec_AbnormalExitPreservesPartialOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("signal kill test requires unix")
	}
	ctx := newProcessCtx()

	result, err := Call(ctx, "Process", "exec", []eval.Value{
		&eval.StringValue{Value: "sh"},
		&eval.ListValue{Elements: []eval.Value{
			&eval.StringValue{Value: "-c"},
			&eval.StringValue{Value: "echo BEFORE_KILL; echo ERR_BEFORE_KILL >&2; kill -9 $$"},
		}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctor, fields := unwrapErr(t, result)
	if ctor != "AbnormalExit" {
		t.Fatalf("error constructor = %q, want AbnormalExit", ctor)
	}
	if len(fields) != 4 {
		t.Fatalf("AbnormalExit expected 4 fields (sigNum, sigName, stdout, stderr), got %d", len(fields))
	}
	sigNum := fields[0].(*eval.IntValue).Value
	stdout := string(fields[2].(*eval.BytesValue).Value)
	stderr := string(fields[3].(*eval.BytesValue).Value)
	if sigNum != int(syscall.SIGKILL) {
		t.Errorf("sigNum = %d, want %d (SIGKILL)", sigNum, int(syscall.SIGKILL))
	}
	if !strings.Contains(stdout, "BEFORE_KILL\n") {
		t.Errorf("AbnormalExit stdout = %q, want to contain %q", stdout, "BEFORE_KILL\n")
	}
	if !strings.Contains(stderr, "ERR_BEFORE_KILL\n") {
		t.Errorf("AbnormalExit stderr = %q, want to contain %q", stderr, "ERR_BEFORE_KILL\n")
	}
}

func TestProcessExec_WaitDelayCleanExitIsOkTruncated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash held-pipe test requires unix")
	}
	pidFile := filepath.Join(t.TempDir(), "bg.pid")
	t.Cleanup(func() {
		raw, err := os.ReadFile(pidFile)
		if err != nil {
			return
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 1 {
			_ = proctree.KillProcess(pid)
		}
	})

	ctx := newProcessCtx()
	// Background sleep holds stdout pipe open past cmd.WaitDelay (5s) while
	// bash itself exits 0 immediately (#1879 repro).
	script := "echo DONE; (sleep 12; true) & echo $! > " + pidFile + "; exit 0"
	result, err := Call(ctx, "Process", "exec", []eval.Value{
		&eval.StringValue{Value: "bash"},
		&eval.ListValue{Elements: []eval.Value{
			&eval.StringValue{Value: "-c"},
			&eval.StringValue{Value: script},
		}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	rec := unwrapOk(t, result)
	if got := rec.Fields["exitCode"].(*eval.IntValue).Value; got != 0 {
		t.Errorf("exitCode = %d, want 0", got)
	}
	if got := rec.Fields["truncated"].(*eval.BoolValue).Value; !got {
		t.Error("truncated = false, want true when WaitDelay force-closes held pipe")
	}
	stdout := string(rec.Fields["stdout"].(*eval.BytesValue).Value)
	if !strings.Contains(stdout, "DONE\n") {
		t.Errorf("stdout = %q, want to contain %q", stdout, "DONE\n")
	}
}

func TestProcessExec_PermissionDeniedPreStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 0644 test requires unix")
	}
	scriptPath := filepath.Join(t.TempDir(), "noexec.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\necho hi\n"), 0644); err != nil {
		t.Fatal(err)
	}

	for _, withAllowlist := range []bool{false, true} {
		ctx := newProcessCtx()
		if withAllowlist {
			if err := ctx.Process.ResolveAllowlist(scriptPath); err != nil {
				t.Fatalf("ResolveAllowlist failed: %v", err)
			}
		}
		result, err := Call(ctx, "Process", "exec", []eval.Value{
			&eval.StringValue{Value: scriptPath},
			&eval.ListValue{Elements: []eval.Value{}},
		})
		if err != nil {
			t.Fatalf("unexpected error (allowlist=%v): %v", withAllowlist, err)
		}

		ctor, fields := unwrapErr(t, result)
		if ctor != "PermissionDenied" {
			t.Fatalf("error constructor (allowlist=%v) = %q, want PermissionDenied", withAllowlist, ctor)
		}
		if len(fields) != 1 || fields[0].(*eval.StringValue).Value != scriptPath {
			t.Errorf("PermissionDenied fields (allowlist=%v) = %v, want [%q]", withAllowlist, fields, scriptPath)
		}
	}
}

func TestProcessExec_HostShutdownKillsInFlightChildGroup(t *testing.T) {
	if !WorkerCancellationSupported() {
		t.Skip("POSIX process-group teardown required")
	}
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "grandchild.pid")
	lateMarker := filepath.Join(dir, "late_marker")

	ctx := newProcessCtx()
	ctx.Process.Timeout = 30 * time.Second

	script := "sleep 30 & echo $! > " + pidFile + "; wait; touch " + lateMarker
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = Call(ctx, "Process", "exec", []eval.Value{
			&eval.StringValue{Value: "sh"},
			&eval.ListValue{Elements: []eval.Value{
				&eval.StringValue{Value: "-c"},
				&eval.StringValue{Value: script},
			}},
		})
	}()

	// Wait for grandchild to start and record its PID.
	var pid int
	deadline := time.Now().Add(3 * time.Second)
	for {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if parsed, perr := strconv.Atoi(strings.TrimSpace(string(raw))); perr == nil && parsed > 1 {
				pid = parsed
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for grandchild pid file")
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Cleanup(func() { _ = proctree.KillProcess(pid) })

	// Simulate runtime SIGTERM/SIGINT shutdown via CloseWorkers (#2034).
	if err := ctx.CloseWorkers(); err != nil {
		t.Fatalf("CloseWorkers() failed: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("exec did not return promptly after host CloseWorkers")
	}

	// Grandchild must be dead and late_marker must never be written.
	killDeadline := time.Now().Add(2 * time.Second)
	for {
		p, findErr := os.FindProcess(pid)
		if findErr != nil {
			break
		}
		if sigErr := p.Signal(syscall.Signal(0)); errors.Is(sigErr, syscall.ESRCH) || errors.Is(sigErr, os.ErrProcessDone) {
			break
		}
		if time.Now().After(killDeadline) {
			t.Fatalf("grandchild %d still alive after host CloseWorkers", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(lateMarker); !os.IsNotExist(err) {
		t.Fatalf("late_marker was written after host shutdown")
	}
}

func TestProcessExec_ClosedOwnerFailsFast(t *testing.T) {
	ctx := newProcessCtx()
	if err := ctx.CloseWorkers(); err != nil {
		t.Fatalf("CloseWorkers() failed: %v", err)
	}

	result, err := Call(ctx, "Process", "exec", []eval.Value{
		&eval.StringValue{Value: "echo"},
		&eval.ListValue{Elements: []eval.Value{&eval.StringValue{Value: "should-not-run"}}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctor, fields := unwrapErr(t, result)
	if ctor != "SpawnFailed" {
		t.Fatalf("error constructor = %q, want SpawnFailed", ctor)
	}
	if len(fields) != 1 || !strings.Contains(fields[0].(*eval.StringValue).Value, "shutting down") {
		t.Errorf("SpawnFailed detail = %v, want shutting down", fields)
	}
}

func TestProcessExec_NestedRuntimeReceivesStopAndReceipt(t *testing.T) {
	if !WorkerCancellationSupported() {
		t.Skip("POSIX runtime lifetime test required")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "nested-ready")

	ctx := newProcessCtx()
	ctx.Process.Timeout = 30 * time.Second

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = Call(ctx, "Process", "exec", []eval.Value{
			&eval.StringValue{Value: exe},
			&eval.ListValue{Elements: []eval.Value{
				&eval.StringValue{Value: "run"},
				&eval.StringValue{Value: "--runtime-lifetime-helper"},
				&eval.StringValue{Value: "cleanup"},
				&eval.StringValue{Value: marker},
			}},
		})
	}()

	// Wait until nested runtime helper is bootstrapped and bound.
	readyDeadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(readyDeadline) {
			t.Fatal("timed out waiting for nested runtime helper ready marker")
		}
		time.Sleep(15 * time.Millisecond)
	}

	bounded, cancel := context.WithTimeout(context.Background(), WorkerShutdownTimeout)
	defer cancel()
	if err := ctx.CloseWorkersContext(bounded); err != nil {
		t.Fatalf("CloseWorkersContext() failed: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("nested exec did not return after CloseWorkersContext")
	}

	if _, err := os.Stat(marker + ".joined"); err != nil {
		t.Fatalf("nested runtime did not execute bound cleanup before exit: %v", err)
	}
}
