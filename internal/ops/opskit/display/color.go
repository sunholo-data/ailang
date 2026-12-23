package display

import (
	"io"
	"os"

	"github.com/fatih/color"
	"golang.org/x/term"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

// The colour decision: ONE place says whether CLI output carries ANSI escapes.
//
// Colour is on only when the writer is a terminal, NO_COLOR is unset or empty
// (https://no-color.org) and TERM is not "dumb". Every colour path in the CLI
// reads this decision: the fatih/color SprintFuncs in cmd/ailang, internal/runner
// and internal/repl obey color.NoColor, which init below sets from it; code that
// composes raw escapes (Dim, the test reporter, the eval-compare formatter)
// asks ColorEnabled or ColorEnabledFor. A piped or captured run — `ailang verify
// x.ail | head`, an agent's tool call — therefore sees plain text.

func init() {
	color.NoColor = !ColorEnabledFor(os.Stdout)
}

// ColorEnabled reports the process-wide decision for stdout, the same switch
// the fatih/color helpers obey.
func ColorEnabled() bool { return !color.NoColor }

// ColorEnabledFor reports whether ANSI colour may be written to w: w must be
// a terminal and the environment must not opt out (NO_COLOR, TERM=dumb).
func ColorEnabledFor(w io.Writer) bool {
	return colorPolicy(isTerminal(w), config.NoColor(), config.Term())
}

// colorPolicy is the decision with its inputs explicit, so it can be tested
// without a terminal.
func colorPolicy(terminal, noColor bool, termType string) bool {
	return terminal && !noColor && termType != "dumb"
}

// isTerminal reports whether w is a file descriptor attached to a terminal.
// Anything that is not an *os.File (a buffer, a pipe wrapper) is not.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || f == nil {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

var faint = color.New(color.Faint).SprintFunc()

// Dim renders s in the terminal's dim attribute when colour is enabled, and
// returns it unchanged otherwise.
func Dim(s string) string { return faint(s) }
