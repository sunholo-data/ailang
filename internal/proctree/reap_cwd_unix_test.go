//go:build unix

package proctree

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// The measured failure: a command started DETACHED (its own process group, like pi's bash
// tool) inside the workspace survives a kill of the agent's group. ReapWorkspace must find it
// by cwd and kill it, and must leave a process outside the workspace alone.
func TestReapWorkspace_KillsDetachedStragglerInWorkspace(t *testing.T) {
	ws := t.TempDir()
	other := t.TempDir()

	straggler := exec.Command("/bin/sh", "-c", "sleep 300")
	straggler.Dir = ws
	straggler.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := straggler.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Kill(-straggler.Process.Pid, syscall.SIGKILL) }()

	bystander := exec.Command("/bin/sh", "-c", "sleep 300")
	bystander.Dir = other
	bystander.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := bystander.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bystander.Process.Kill(); _, _ = bystander.Process.Wait() }()

	time.Sleep(200 * time.Millisecond) // let both reach their cwd before the scan

	found, err := ReapWorkspace(ws)
	if err != nil {
		t.Fatalf("ReapWorkspace: %v", err)
	}
	if len(found) == 0 {
		t.Fatal("found no process in the workspace; the detached straggler survived")
	}
	// The straggler sleeps 300s, so it exits within the deadline ONLY if the reap killed it.
	// (A bare Wait here passed with the kill removed: it simply waited the sleep out.)
	exited := make(chan struct{})
	go func() { _, _ = straggler.Process.Wait(); close(exited) }()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatalf("straggler %d still running 5s after reap", straggler.Process.Pid)
	}
	if !alive(bystander.Process.Pid) {
		t.Errorf("bystander %d outside the workspace was killed", bystander.Process.Pid)
	}
}

func TestReapWorkspace_RefusesRootAndHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	for _, dir := range []string{"/", "/tmp", home} {
		if _, err := ReapWorkspace(dir); err == nil {
			t.Errorf("ReapWorkspace(%q) did not refuse", dir)
		}
	}
	if found, err := ReapWorkspace(""); err != nil || found != nil {
		t.Errorf("empty dir: found=%v err=%v, want a no-op", found, err)
	}
}

// The 2026-12-03 straggler: the agent ran `cd /tmp && python3 <workspace>/solution.py`, so
// its cwd was outside the workspace and the cwd scan missed it. Its argv still names the
// workspace. A process naming a SIBLING whose name extends the workspace's must survive.
func TestReapWorkspace_KillsStragglerThatLeftTheWorkspace(t *testing.T) {
	ws := t.TempDir()
	sibling := ws + "2"
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sibling)

	start := func(arg string) *exec.Cmd {
		c := exec.Command("/bin/sh", "-c", "sleep 300; true", arg) // two commands: sh cannot exec-replace itself, so arg stays in its argv
		c.Dir = os.TempDir()
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		return c
	}
	straggler := start(ws + "/solution.py")
	defer func() { _ = syscall.Kill(-straggler.Process.Pid, syscall.SIGKILL) }()
	bystander := start(sibling + "/solution.py")
	defer func() { _ = bystander.Process.Kill(); _, _ = bystander.Process.Wait() }()
	time.Sleep(200 * time.Millisecond)

	if _, err := ReapWorkspace(ws); err != nil {
		t.Fatalf("ReapWorkspace: %v", err)
	}
	exited := make(chan struct{})
	go func() { _, _ = straggler.Process.Wait(); close(exited) }()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatalf("straggler %d naming the workspace still running 5s after reap", straggler.Process.Pid)
	}
	if !alive(bystander.Process.Pid) {
		t.Errorf("bystander %d naming a sibling directory was killed", bystander.Process.Pid)
	}
}

func TestArgvNamesDir(t *testing.T) {
	d := "/private/var/folders/x/T/ailang_eval/run_1"
	for argv, want := range map[string]bool{
		"python3 " + d + "/solution.py":  true,
		"ls " + d:                        true,
		"cat '" + d + "'":                true,
		"python3 " + d + "2/solution.py": false,
		"python3 /tmp/solution.py":       false,
	} {
		if got := argvNamesDir(argv, d); got != want {
			t.Errorf("argvNamesDir(%q) = %v, want %v", argv, got, want)
		}
	}
}
