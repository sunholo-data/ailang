package main

import (
	"strings"
	"testing"
)

func TestRunStreamFlags_ProcessLifecycleAndSelectEventsWith(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	prog := `module prog
import std/io (println)
import std/stream (asyncExecProcessLines, selectEventsWith, StreamEvent, SourceText, ProcessExited, SelectStopReason, AllSourcesClosed, HandlerStopped, IdleTimedOut, MaxDurationReached, HandlerError)

export func main() -> () ! {IO, Stream, Process} = {
  let w = asyncExecProcessLines("sh", ["-c", "echo alpha; echo beta; exit 3"], "worker", 5);
  let reason = selectEventsWith([w], { idleTimeoutMs: 0, maxDurationMs: 0 }, \evt. match evt {
    SourceText(name, line) => { println("LINE:${name}:${line}"); true },
    ProcessExited(name, code) => { println("EXIT:${name}:${show(code)}"); true },
    _ => true
  });
  match reason {
    AllSourcesClosed => println("REASON:AllSourcesClosed"),
    HandlerStopped => println("REASON:HandlerStopped"),
    IdleTimedOut => println("REASON:IdleTimedOut"),
    MaxDurationReached => println("REASON:MaxDurationReached"),
    HandlerError(m) => println("REASON:HandlerError:${m}")
  }
}
`
	f := writeAil(t, dir, "stream_lifecycle.ail", prog)
	stdout, stderr, code := runAilangBin(t, bin, "run", "--caps", "IO,Stream,Process", "--stream-idle-timeout", "10s", "--stream-max-duration", "30s", f)
	if code != 0 {
		t.Fatalf("ailang run failed (exit %d):\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	wantLines := []string{
		"LINE:worker:alpha",
		"LINE:worker:beta",
		"EXIT:worker:3",
		"REASON:AllSourcesClosed",
	}
	lastIdx := -1
	for _, want := range wantLines {
		idx := strings.Index(stdout, want)
		if idx < 0 {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
			continue
		}
		if idx <= lastIdx {
			t.Errorf("stdout order violation for %q:\n%s", want, stdout)
		}
		lastIdx = idx
	}
}

func TestRunStreamFlags_Validation(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	f := writeAil(t, dir, "noop.ail", "module prog\nexport func main() -> () ! {IO} = println(\"ok\")\n")

	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "idle_timeout_needs_stream_cap",
			args:    []string{"run", "--caps", "IO", "--stream-idle-timeout", "10s", f},
			wantErr: "--stream-idle-timeout needs --caps Stream",
		},
		{
			name:    "max_duration_needs_stream_cap",
			args:    []string{"run", "--caps", "IO", "--stream-max-duration", "1h", f},
			wantErr: "--stream-max-duration needs --caps Stream",
		},
		{
			name:    "idle_timeout_zero_rejected",
			args:    []string{"run", "--caps", "IO,Stream", "--stream-idle-timeout", "0s", f},
			wantErr: "--stream-idle-timeout must be positive",
		},
		{
			name:    "max_duration_negative_rejected",
			args:    []string{"run", "--caps", "IO,Stream", "--stream-max-duration", "-1m", f},
			wantErr: "--stream-max-duration must be positive",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runAilangBin(t, bin, tc.args...)
			if code == 0 {
				t.Fatalf("expected non-zero exit, got 0\nstdout: %s\nstderr: %s", stdout, stderr)
			}
			combined := stdout + stderr
			if !strings.Contains(combined, tc.wantErr) {
				t.Errorf("output missing %q:\nstdout: %s\nstderr: %s", tc.wantErr, stdout, stderr)
			}
		})
	}
}
