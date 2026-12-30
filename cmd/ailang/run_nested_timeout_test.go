//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// processDead reports whether pid is no longer running (ESRCH, or an unreaped
// Linux zombie in containers whose PID 1 does not reap reparented children).
func processDead(pid int) bool {
	if syscall.Kill(pid, 0) == syscall.ESRCH {
		return true
	}
	if runtime.GOOS == "linux" {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return true
		}
		if idx := strings.LastIndexByte(string(raw), ')'); idx >= 0 && idx+2 < len(raw) {
			return raw[idx+2] == 'Z'
		}
	}
	return false
}

// Regression test for #3094: when an AILANG program launches another `ailang run`
// via std/process.execWith, a timeout in the inner program must kill the inner
// command's whole process group promptly — without waiting 5s for WaitDelay and
// without leaving descendants running.
func TestNestedAilangExecTimeoutKillsGrandchildren(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "grandchild.pid")
	survivedFile := filepath.Join(dir, "survived.marker")

	script := fmt.Sprintf("echo first; (sleep 1; touch %q) & echo $! > %q; sleep 43", survivedFile, pidFile)
	inner := writeAil(t, dir, "inner.ail", fmt.Sprintf(`module inner
import std/clock (now)
import std/io (println)
import std/process (execWith, Timeout)
import std/result (Ok, Err)
export func main() -> () ! {IO, Process, Clock} {
  let began = now()
  match execWith({ cmd: "sh", args: ["-c", %q], env: [], clearEnv: false, cwd: "", timeoutMs: 300 }) {
    Err(Timeout(ms, _, _)) => println("timeout ${show(ms)} after ${show(now() - began)}"),
    other => println(show(other))
  }
}
`, script))

	outer := writeAil(t, dir, "outer.ail", fmt.Sprintf(`module outer
import std/bytes as B
import std/io (println)
import std/process (execWith)
import std/result (Ok, Err)
export func main() -> () ! {IO, Process} = match execWith({ cmd: %q, args: ["run", "--caps", "IO,Process,Clock", "--entry", "main", %q], env: [], clearEnv: false, cwd: "", timeoutMs: 20000 }) {
  Ok(o) => println(B.toString(o.stdout)),
  Err(e) => println(show(e))
}
`, bin, inner))

	stdout, stderr, code := testutil.RunBounded(t, dir, 30*time.Second, bin, "run", "--caps", "IO,Process", "--entry", "main", outer)
	if code != 0 {
		t.Fatalf("outer exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}

	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("grandchild never recorded pid: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		t.Fatalf("invalid grandchild pid %q", raw)
	}
	t.Cleanup(func() {
		if !processDead(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})

	// Parse "timeout <ms> after <wall>" and verify it did not block for the 5s WaitDelay.
	var reportedMs, wallMs int64
	if _, err := fmt.Sscanf(strings.TrimSpace(stdout), "timeout %d after %d", &reportedMs, &wallMs); err != nil {
		t.Fatalf("unexpected stdout %q (stderr: %s)", stdout, stderr)
	}
	if reportedMs >= 3000 || wallMs >= 3000 {
		t.Fatalf("inner timeout delayed by WaitDelay: reported=%dms wall=%dms (want <3000ms)\nstdout: %s", reportedMs, wallMs, stdout)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if processDead(pid) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !processDead(pid) {
		t.Fatalf("grandchild %d still alive after inner execWith timed out", pid)
	}
	if _, err := os.Stat(survivedFile); err == nil {
		t.Fatalf("grandchild survived past timeout and created %s", survivedFile)
	}
}

// Companion invariant for #3094 (and #3008): when the OUTER program's execWith
// timeoutMs stops a nested `ailang run`, cooperative runlife shutdown must kill
// the inner program's own process-group children and allow the outer program to
// handle Err(Timeout(...)) and exit 0 cleanly.
func TestNestedAilangOuterTimeoutCleansUpInnerGrandchildren(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "grandchild.pid")
	survivedFile := filepath.Join(dir, "survived.marker")

	script := fmt.Sprintf("(sleep 3; touch %q) & echo $! > %q; sleep 43", survivedFile, pidFile)
	inner := writeAil(t, dir, "inner.ail", fmt.Sprintf(`module inner
import std/io (println)
import std/process (execWith)
export func main() -> () ! {IO, Process} = {
  let _ = execWith({ cmd: "sh", args: ["-c", %q], env: [], clearEnv: false, cwd: "", timeoutMs: 20000 });
  println("inner-done")
}
`, script))

	// Warm compile cache for inner.ail so it reaches execWith well before outer's timeout.
	if _, stderr, code := testutil.RunBounded(t, dir, 30*time.Second, bin, "check", inner); code != 0 {
		t.Fatalf("check inner.ail failed (%d): %s", code, stderr)
	}

	outer := writeAil(t, dir, "outer.ail", fmt.Sprintf(`module outer
import std/io (println)
import std/process (execWith, Timeout)
import std/result (Ok, Err)
export func main() -> () ! {IO, Process} = match execWith({ cmd: %q, args: ["run", "--caps", "IO,Process", "--entry", "main", %q], env: [], clearEnv: false, cwd: "", timeoutMs: 1500 }) {
  Err(Timeout(_, _, _)) => println("outer-timeout"),
  other => println(show(other))
}
`, bin, inner))

	stdout, stderr, code := testutil.RunBounded(t, dir, 30*time.Second, bin, "run", "--caps", "IO,Process", "--entry", "main", outer)
	if code != 0 {
		t.Fatalf("outer exit %d (expected 0 after handling Timeout)\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "outer-timeout") {
		t.Fatalf("expected outer-timeout in stdout, got %q (stderr: %s)", stdout, stderr)
	}

	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("inner grandchild never recorded pid before outer timeout: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		t.Fatalf("invalid grandchild pid %q", raw)
	}
	t.Cleanup(func() {
		if !processDead(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if processDead(pid) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !processDead(pid) {
		t.Fatalf("inner grandchild %d still alive after outer execWith timed out", pid)
	}
	if _, err := os.Stat(survivedFile); err == nil {
		t.Fatalf("inner grandchild survived past outer timeout and created %s", survivedFile)
	}
}

// Containment invariant: under --policy, a nested `ailang run` launched via
// execWith must still stay inside the policy worker's process group so that a
// policy timeout_ms kills its grandchildren too.
func TestRunPolicy_NestedExecTimeoutKillsDescendants(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	sandbox := filepath.Join(dir, "sandbox")
	if err := os.MkdirAll(sandbox, 0755); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(sandbox, "grandchild.pid")

	inner := writeAil(t, sandbox, "inner.ail", fmt.Sprintf(`module inner
import std/io (println)
import std/process (execWith)
export func main() -> () ! {IO, Process} = {
  let _ = execWith({ cmd: "sh", args: ["-c", "echo $$ > %s; sleep 120"], env: [], clearEnv: false, cwd: "", timeoutMs: 30000 });
  println("done")
}
`, pidFile))

	if _, stderr, code := testutil.RunBounded(t, sandbox, 30*time.Second, bin, "check", inner); code != 0 {
		t.Fatalf("check inner.ail failed (%d): %s", code, stderr)
	}

	writeAil(t, sandbox, "outer.ail", fmt.Sprintf(`module outer
import std/io (println)
import std/process (execWith)
export func main() -> () ! {IO, Process} = {
  let _ = execWith({ cmd: %q, args: ["run", "--caps", "IO,Process", "--entry", "main", %q], env: [], clearEnv: false, cwd: "", timeoutMs: 30000 });
  println("done")
}
`, bin, inner))

	pol := writePolicy(t, dir, fmt.Sprintf(
		"security_mode = \"trusted_host\"\nallowed_caps = [\"IO\", \"FS\", \"Process\"]\nfs_sandbox = \"${SANDBOX}\"\nprocess_allow = [%q, \"sh\"]\nentry = \"main\"\ntimeout_ms = 5000\nmax_output_bytes = 0\n",
		bin,
	))

	_, stderr, code := testutil.RunBounded(t, sandbox, 30*time.Second, bin, "run", "--policy", pol, "outer.ail")
	if code != 3 || !strings.Contains(stderr, `"reason":"timeout"`) {
		t.Fatalf("expected policy timeout exit 3, got %d\nstderr: %s", code, stderr)
	}

	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("nested grandchild never recorded pid: %v\nstderr: %s", err, stderr)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		t.Fatalf("invalid grandchild pid %q", raw)
	}
	t.Cleanup(func() {
		if !processDead(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if processDead(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("nested grandchild %d survived policy timeout_ms group kill", pid)
}
