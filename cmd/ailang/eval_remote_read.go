package main

import (
	"io"

	"github.com/sunholo-data/ailang/internal/clikit"
)

func guardEvalRemoteRead(command string, args []string, warningWriter io.Writer) error {
	return clikit.GuardEvalRemoteRead(command, args, warningWriter)
}
