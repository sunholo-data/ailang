package display

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/fatih/color"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

// TestColorPolicy pins the one colour decision: on only for a terminal with
// no NO_COLOR and a TERM that is not dumb.
func TestColorPolicy(t *testing.T) {
	cases := []struct {
		name     string
		terminal bool
		noColor  bool
		term     string
		want     bool
	}{
		{"terminal, no opt-out", true, false, "xterm-256color", true},
		{"terminal, TERM unset", true, false, "", true},
		{"not a terminal", false, false, "xterm-256color", false},
		{"NO_COLOR set on a terminal", true, true, "xterm-256color", false},
		{"TERM=dumb on a terminal", true, false, "dumb", false},
		{"not a terminal and NO_COLOR", false, true, "", false},
	}
	for _, c := range cases {
		if got := colorPolicy(c.terminal, c.noColor, c.term); got != c.want {
			t.Errorf("%s: colorPolicy(%v, %v, %q) = %v, want %v", c.name, c.terminal, c.noColor, c.term, got, c.want)
		}
	}
}

// TestColorEnabledFor_NonTerminalWriters: a buffer, a pipe and a nil file are
// never terminals, so no colour whatever the environment says.
func TestColorEnabledFor_NonTerminalWriters(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	var nilFile *os.File
	for name, wr := range map[string]interface{ Write([]byte) (int, error) }{
		"bytes.Buffer": &bytes.Buffer{},
		"pipe":         w,
		"nil *os.File": nilFile,
	} {
		if ColorEnabledFor(wr) {
			t.Errorf("ColorEnabledFor(%s) = true, want false", name)
		}
	}
}

// TestNoColorEnv: NO_COLOR is read through internal/config, any non-empty
// value counts (https://no-color.org).
func TestNoColorEnv(t *testing.T) {
	for _, v := range []string{"1", "true", "0", " "} {
		t.Setenv("NO_COLOR", v)
		if colorPolicy(true, config.NoColor(), "xterm") {
			t.Errorf("NO_COLOR=%q left colour on", v)
		}
	}
	t.Setenv("NO_COLOR", "")
	if !colorPolicy(true, config.NoColor(), "xterm") {
		t.Error("empty NO_COLOR turned colour off")
	}
}

// TestDim_FollowsTheSwitch: Dim emits the faint escape only when colour is on.
func TestDim_FollowsTheSwitch(t *testing.T) {
	saved := color.NoColor
	defer func() { color.NoColor = saved }()

	color.NoColor = false
	if got := Dim("x"); !strings.HasPrefix(got, "\x1b[2mx\x1b[") {
		t.Errorf("colour on: Dim(x) = %q, want the faint escape", got)
	}
	color.NoColor = true
	if got := Dim("x"); got != "x" {
		t.Errorf("colour off: Dim(x) = %q, want plain x", got)
	}
}

// TestProcessDecision_PipedStdout re-runs this test binary with stdout as a
// pipe and checks the decision init made for the whole process: a piped run
// (`ailang verify x.ail | head`) carries no escape, NO_COLOR or not.
func TestProcessDecision_PipedStdout(t *testing.T) {
	if os.Getenv("AILANG_DISPLAY_COLOR_CHILD") == "1" {
		os.Stdout.WriteString("[" + Dim("dim") + "]")
		os.Exit(0)
	}
	for _, noColor := range []string{"", "1"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestProcessDecision_PipedStdout$")
		cmd.Env = append(os.Environ(), "AILANG_DISPLAY_COLOR_CHILD=1", "NO_COLOR="+noColor, "TERM=xterm-256color")
		out, err := cmd.Output() // stdout is a pipe
		if err != nil {
			t.Fatalf("child (NO_COLOR=%q): %v", noColor, err)
		}
		if strings.Contains(string(out), "\x1b") {
			t.Errorf("piped stdout (NO_COLOR=%q) carried an escape: %q", noColor, out)
		}
		if !strings.Contains(string(out), "[dim]") {
			t.Errorf("piped stdout (NO_COLOR=%q) = %q, want [dim]", noColor, out)
		}
	}
}
