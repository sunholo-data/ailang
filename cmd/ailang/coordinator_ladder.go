package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/coordinator"
)

// coordinatorLadder is `ailang coordinator ladder` (M-COUNTING-HOUSE-DISCIPLINE
// M7): the autonomy ladder's rows, their open promotion proposals, and the
// answers to them. Promotions are Mark's (D1); demotion is automatic and needs
// no command, except `harm`, which reports an H2/H3 nothing detects yet (a
// revert, a red dev bisected to a task, a recalled message).
func coordinatorLadder(args []string) error {
	usage := func() {
		fmt.Println("Usage: ailang coordinator ladder <list|approve|reject|harm> [--remote gcp]")
		fmt.Println()
		fmt.Println("  list [--json]                                   every row: tier, evidence, open proposal, last change")
		fmt.Println("  approve <row-id> <proposal-id>                  move the row one tier up (attended only, D1)")
		fmt.Println("  reject  <row-id> <proposal-id> --reason \"...\"   record why; the rule files again only on fresh evidence")
		fmt.Println("  harm <task-id> <H2|H3> --kind <kind> [--target <t>] --reason \"...\"")
		fmt.Println("                                                  record after-the-fact harm; demotes the row one tier")
	}
	if len(args) == 0 {
		usage()
		return nil
	}
	sub := args[0]
	fs := flag.NewFlagSet("coordinator ladder "+sub, flag.ContinueOnError)
	remote := fs.String("remote", "", "plane: local|gcp (default $AILANG_STORAGE_COORDINATOR, then $AILANG_STORAGE)")
	stateDir := fs.String("state-dir", "", "local state dir (local mode only)")
	asJSON := fs.Bool("json", false, "emit JSON")
	reason := fs.String("reason", "", "why (reject, harm)")
	kind := fs.String("kind", "", "write-intent kind the harm came from (harm)")
	target := fs.String("target", "", "the row's target, e.g. a handoff's agent (harm)")
	pos, err := parseInterleaved(fs, args[1:])
	if err != nil {
		return err
	}

	ctx := context.Background()
	bundle, err := openCoordinatorStore(ctx, *remote, *stateDir)
	if err != nil {
		return err
	}
	defer bundle.Close()
	store, ok := bundle.Store.(coordinator.IntentLadderStore)
	if !ok {
		return fmt.Errorf("the %s store keeps no ladder", bundle.Mode)
	}
	fmt.Fprintf(os.Stderr, "store: %s\n", bundle.Mode)

	switch sub {
	case "list":
		return ladderList(ctx, store, *asJSON)
	case "approve", "reject":
		if len(pos) != 2 {
			return fmt.Errorf("usage: coordinator ladder %s <row-id> <proposal-id>", sub)
		}
		if sub == "reject" && strings.TrimSpace(*reason) == "" {
			return fmt.Errorf("a rejection needs --reason: it is what stops the same proposal coming back")
		}
		who, err := ladderDecider()
		if err != nil {
			return err
		}
		// The CLI has no live registry: the coordinator applies the row on its
		// next tick (within five minutes) or at start-up.
		row, err := coordinator.DecideLadderProposal(ctx, coordinator.LadderDeps{Store: store}, pos[0], pos[1], sub == "approve", who, *reason)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s: %s is now %s (the coordinator applies it within five minutes)\n", sub, pos[1], row.Key, row.Tier)
		return nil
	case "harm":
		if len(pos) != 2 || *kind == "" || strings.TrimSpace(*reason) == "" {
			return fmt.Errorf("usage: coordinator ladder harm <task-id> <H2|H3> --kind <kind> [--target <t>] --reason \"...\"")
		}
		reg, _, err := approvalRegistry(bundle.Mode)
		if err != nil {
			return fmt.Errorf("loading the plane's agents: %w", err)
		}
		who := config.User() + ": " + *reason
		row, err := coordinator.ReportTaskHarm(ctx, coordinator.LadderDeps{Store: store, Registry: reg, Msgs: bundle.MsgStore},
			bundle.Store, pos[0], *kind, *target, pos[1], who)
		if err != nil {
			return err
		}
		fmt.Printf("recorded %s on %s; %s is now %s\n", pos[1], pos[0], row.Key, row.Tier)
		return nil
	default:
		usage()
		return fmt.Errorf("unknown ladder subcommand %q", sub)
	}
}

// ladderDecider is who answers a proposal. D1: promotions are Mark's, so an
// unattended session (a mission controller, a coordinator task) is refused.
// Like the approval authority, this routes a fleet that follows its
// configuration; it is not a control against one that does not.
func ladderDecider() (string, error) {
	if config.MissionControlActive() || config.ControllerID() != "" || config.TaskID() != "" {
		return "", fmt.Errorf("promotion proposals are answered by the operator (D1), not by an unattended session; surface it instead")
	}
	who := config.User()
	if who == "" {
		return "", fmt.Errorf("cannot tell who is deciding ($USER is empty)")
	}
	return who, nil
}

func ladderList(ctx context.Context, store coordinator.IntentLadderStore, asJSON bool) error {
	rows, err := store.ListLadderRows(ctx)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if len(rows) == 0 {
		fmt.Println("No ladder rows yet: every row is at its config tier.")
		return nil
	}
	for _, r := range rows {
		ev := r.Evidence
		fmt.Printf("%s  [%s]  tier %s (config %s)\n", r.Key.ID(), r.Key, r.Tier, r.ConfigTier)
		fmt.Printf("    evidence: decided %d (unchanged %d), shadow %d (shadow pass %d, primary pass %d), H2/H3 %d, outcome_unknown streak %d\n",
			ev.Decided, ev.ApprovedUnchanged, ev.ShadowRuns, ev.ShadowPasses, ev.PrimaryPasses, ev.HarmH2H3, r.UnknownStreak)
		if p := r.Proposal; p != nil {
			fmt.Printf("    proposal %s: %s → %s, %s", p.ID, p.From, p.To, p.Status)
			if p.Reason != "" {
				fmt.Printf(" (%s)", p.Reason)
			}
			fmt.Println()
		}
		if n := len(r.Log); n > 0 {
			c := r.Log[n-1]
			fmt.Printf("    last: %s %s → %s, %s, by %s\n", c.At.Format("2006-01-02 15:04"), c.From, c.To, c.Rule, c.Who)
		}
	}
	return nil
}

// parseInterleaved parses flags wherever they sit among the positional
// arguments (`approve <row> <proposal> --remote gcp` and `--remote gcp approve
// ...` both work), returning the positionals in order.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := parseNormalizedFlags(fs, args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}
