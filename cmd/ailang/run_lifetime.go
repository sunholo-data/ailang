package main

import (
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/proctree"
	"github.com/sunholo-data/ailang/internal/runlife"
	"os"
)

func bootstrapRunLifetime() error {
	session, err := runlife.Bootstrap(config.Raw(runlife.MetadataEnv), os.Exit, func() { _ = proctree.KillOwnGroup() })
	if session.GroupContained() {
		// A --policy owner contains this run by killing its process group, so
		// exec subprocesses must stay inside that group. Plain nested `ailang
		// run` sessions stop cooperatively over runlife instead, letting their
		// own exec timeouts isolate and kill each child's process group (#3094).
		proctree.StayInOwnerGroup()
	}
	return err
}
func completeRunLifetime() { runlife.Complete(nil) }

// Early CLI exits have no execution owner, but must still close admission and
// acknowledge cleanup to an inherited owner. os.Exit does not run defers.
func exitRunLifetime(code int) {
	completeRunLifetime()
	os.Exit(code)
}
