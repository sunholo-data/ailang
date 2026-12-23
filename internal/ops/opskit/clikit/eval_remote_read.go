package clikit

import (
	"fmt"
	"io"
	"strings"
)

var evalRemoteReadCommands = map[string]struct{}{
	"eval": {}, "eval-analyze": {}, "eval-compare": {}, "eval-paired": {}, "eval-censored-pairs": {},
	"eval-matrix": {}, "eval-sweet-spot": {}, "eval-summary": {}, "eval-report": {},
	"eval-suite": {}, "eval-elo": {}, "eval-trend": {}, "eval-publish": {},
	"eval-chains": {},
}

func normalizeRemoteFlag(arg string) (string, bool) {
	if len(arg) < 2 || arg[0] != '-' || arg == "--" {
		return "", false
	}
	name := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if before, _, found := strings.Cut(name, "="); found {
		return before, true
	}
	return name, false
}

// GuardEvalRemoteRead rejects --remote on eval-* commands per D-15.
func GuardEvalRemoteRead(command string, args []string, warningWriter io.Writer) error {
	if _, guarded := evalRemoteReadCommands[command]; !guarded {
		return nil
	}
	displayCommand := command
	if command == "eval-chains" && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		displayCommand += " " + args[0]
	}
	for i, arg := range args {
		name, hasValue := normalizeRemoteFlag(arg)
		if name != "remote" {
			continue
		}
		if !hasValue && i+1 == len(args) {
			return fmt.Errorf("%s: --remote requires a mode", displayCommand)
		}
		return fmt.Errorf("%s remote read is view-scoped per D-15; register demand at #698 part 1", displayCommand)
	}
	return nil
}
