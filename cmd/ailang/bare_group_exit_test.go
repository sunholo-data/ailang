package main

import (
	"strings"
	"testing"
)

// TestBareGroup_NoSubcommandExitsOne verifies that every group command in
// cmd/ailang exits 1 (usage error, not 0) when invoked with no subcommand.
func TestBareGroup_NoSubcommandExitsOne(t *testing.T) {
	bin := cliTestBin(t)

	for _, name := range []string{"pkg", "dev", "ops"} {
		t.Run(name, func(t *testing.T) {
			res := runCLIIsolated(t, bin, name)
			if res.timedOut {
				t.Fatalf("`ailang %s` with no subcommand did not exit", name)
			}
			if res.exitCode != 1 {
				t.Errorf("`ailang %s` exit code = %d, want 1 — no subcommand is a usage error\nstdout: %s\nstderr: %s",
					name, res.exitCode, firstLines(res.stdout, 5), firstLines(res.stderr, 5))
			}
			if strings.TrimSpace(res.stdout+res.stderr) == "" {
				t.Errorf("`ailang %s` exited %d silently", name, res.exitCode)
			}
		})
	}
}

// TestBareGroup_HelpStillExitsZero verifies that asking for help on a group
// exits 0 and prints help naming the group.
func TestBareGroup_HelpStillExitsZero(t *testing.T) {
	bin := cliTestBin(t)
	for _, name := range []string{"pkg", "dev", "ops"} {
		for _, flag := range []string{"--help", "-h"} {
			t.Run(name+" "+flag, func(t *testing.T) {
				res := runCLIIsolated(t, bin, name, flag)
				if res.timedOut {
					t.Fatalf("`ailang %s %s` did not exit", name, flag)
				}
				if res.exitCode != 0 {
					t.Errorf("`ailang %s %s` exit code = %d, want 0\nstdout: %s\nstderr: %s",
						name, flag, res.exitCode, firstLines(res.stdout, 5), firstLines(res.stderr, 5))
				}
				if !strings.Contains(res.stdout, "ailang "+name) {
					t.Errorf("`ailang %s %s` printed no help naming the command on stdout:\n%s",
						name, flag, firstLines(res.stdout, 10))
				}
			})
		}
	}
}
