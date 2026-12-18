package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// pkgCheckpointSubcommands are the checkpoint verbs of `ailang pkg`
// (M-PKG-PARALLEL-AGENTS C2): `checkpoint` and `checkpoints`.
func pkgCheckpointSubcommands() []Command {
	return []Command{
		{
			Name:      "checkpoint",
			Authority: []pkg.Authority{pkg.AuthHomeWrite},
			Summary:   "Publish a validated snapshot for resolve = \"checkpoint\" dependents ([dir] [--dry-run])",
			Run:       pkgCheckpointCommand,
		},
		{
			Name:    "checkpoints",
			Summary: "List a package's checkpoint history, newest first ([dir|vendor/name] [--json])",
			Run:     pkgCheckpointsCommand,
		},
	}
}

func pkgCheckpointCommand(args []string) error {
	fs := flag.NewFlagSet("checkpoint", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "Snapshot, validate and measure, then report the class vs HEAD; publish nothing")
	agent := fs.String("agent", "", "Agent ID recorded in the checkpoint and the HEAD history")
	help := fs.Bool("help", false, "Show help")
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return err
	}
	if *help || len(pos) > 1 {
		fmt.Println("Usage: ailang pkg checkpoint [dir] [--dry-run] [--agent ID]")
		fmt.Println()
		fmt.Println("Snapshots the package (default: the current directory), pins its dependency closure,")
		fmt.Println("type-checks and tests the SNAPSHOT, then publishes it to the checkpoint store and moves")
		fmt.Println("HEAD. Dependents with resolve = \"checkpoint\" build from it, never from live source.")
		fmt.Println("Red code publishes nothing. Every path dependency must itself resolve to a checkpoint (MOD021).")
		return nil
	}
	dir := "."
	if len(pos) == 1 {
		dir = pos[0]
	}
	out, err := runPkgCheckpoint(checkpointOptions{dir: dir, dryRun: *dryRun, agent: *agent})
	if err != nil {
		return err
	}
	printCheckpointOutcome(os.Stdout, out, *dryRun)
	return nil
}

func pkgCheckpointsCommand(args []string) error {
	fs := flag.NewFlagSet("checkpoints", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "Print the history as JSON")
	help := fs.Bool("help", false, "Show help")
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return err
	}
	if *help || len(pos) > 1 {
		fmt.Println("Usage: ailang pkg checkpoints [dir|vendor/name] [--json]")
		fmt.Println()
		fmt.Println("Lists a package's checkpoints from HEAD's history, newest first (* = HEAD), with the")
		fmt.Println("store's size. A vendor/name is looked up in the current checkout's store.")
		return nil
	}
	target := "."
	if len(pos) == 1 {
		target = pos[0]
	}
	storeDir, name := target, target
	if m, mErr := pkg.LoadManifest(target); mErr == nil {
		name = m.Package.Name
	} else if storeDir, err = filepath.Abs("."); err != nil {
		return err
	}
	store, err := pkg.StoreForPackage(storeDir)
	if err != nil {
		return err
	}
	return printCheckpointHistory(os.Stdout, store, name, *asJSON)
}
