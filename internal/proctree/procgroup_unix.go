//go:build unix

package proctree

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

func setProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

func killProcessGroup(pid int) error {
	return killProcessGroupWith(pid, syscall.Kill)
}

func killProcessGroupWith(pid int, kill func(int, syscall.Signal) error) error {
	err := kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	// Darwin can find a group while its last member disappears, then return
	// EPERM because there is nobody left to signal. Confirm absence without
	// sending another termination signal; retain every real permission error.
	return resolveGroupErrorWith(pid, err, 0, kill)
}

func killProcess(pid int) error {
	err := syscall.Kill(pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func resolveGroupError(pid int, err error) error {
	retries := 0
	// After Wait, Darwin can still see a zombie-only group until the
	// last descendant is reaped. Allow 1+2+4+8+16 ms for it to disappear.
	if runtime.GOOS == "darwin" {
		retries = darwinReapRetries
	}
	return resolveGroupErrorWith(pid, err, retries, syscall.Kill)
}

const darwinReapRetries = 5

func resolveGroupErrorWith(pid int, err error, retries int, probe func(int, syscall.Signal) error) error {
	// Do not clear wrapped/joined errors that might also carry I/O failures.
	if err != syscall.EPERM {
		return err
	}
	for attempt := 0; ; attempt++ {
		switch probe(-pid, 0) {
		case syscall.ESRCH:
			return nil
		case nil, syscall.EPERM:
			if attempt >= retries {
				return err
			}
			time.Sleep(time.Millisecond << attempt)
		default:
			return err
		}
	}
}

// KillOwnGroup is exclusively the inherited policy lifeline backstop. It refuses
// an interactive host group and validates self ownership before signalling.
func KillOwnGroup() error {
	pid := os.Getpid()
	group, err := syscall.Getpgid(pid)
	if err != nil {
		return err
	}
	if pid <= 0 || group != pid {
		return fmt.Errorf("runtime does not own its process group")
	}
	return KillGroup(pid)
}
