package runner

import (
	"github.com/fatih/color"

	"github.com/sunholo-data/ailang/internal/display"
)

// Colour helpers for the status lines Run prints. The same fatih/color
// SprintFuncs cmd/ailang uses, so output is byte-identical to the CLI's own
// (color.NoColor is one process-wide switch, set by internal/display from the
// TTY + NO_COLOR decision; dim is display.Dim itself).
var (
	green  = color.New(color.FgGreen).SprintFunc()
	red    = color.New(color.FgRed).SprintFunc()
	yellow = color.New(color.FgYellow).SprintFunc()
	cyan   = color.New(color.FgCyan).SprintFunc()
	bold   = color.New(color.Bold).SprintFunc()
	dim    = display.Dim
)
