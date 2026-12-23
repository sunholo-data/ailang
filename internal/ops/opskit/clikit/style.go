package clikit

import (
	"github.com/fatih/color"
	"github.com/sunholo-data/ailang/internal/ops/opskit/display"
)

// Terminal color helpers shared across CLI packages.
var (
	Green   = color.New(color.FgGreen).SprintFunc()
	Red     = color.New(color.FgRed).SprintFunc()
	Yellow  = color.New(color.FgYellow).SprintFunc()
	Cyan    = color.New(color.FgCyan).SprintFunc()
	Blue    = color.New(color.FgBlue).SprintFunc()
	Magenta = color.New(color.FgMagenta).SprintFunc()
	Bold    = color.New(color.Bold).SprintFunc()
)

// Dim renders text in the terminal's dim attribute when colour is enabled.
func Dim(s string) string { return display.Dim(s) }
