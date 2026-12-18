package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// The lease verbs of `ailang pkg` (M-PKG-PARALLEL-AGENTS C3). A lease says
// one agent owns one package of this checkout for a while. It is advisory:
// `pkg commit` and the PreToolUse hook template
// (docs/internal/hooks/pkg-lease-guard.sh) honour it; the compiler does not.

const leaseAgentHelp = "agent ID (default: AILANG_AGENT_ID)"

func pkgClaimCommand(args []string) error   { return runPkgClaim(os.Stdout, args) }
func pkgReleaseCommand(args []string) error { return runPkgRelease(os.Stdout, args) }
func pkgClaimsCommand(args []string) error  { return runPkgClaims(os.Stdout, args) }
func pkgCommitCommand(args []string) error  { return runPkgCommit(os.Stdout, args) }

// leaseFlags is a FlagSet whose usage goes to w; flags may follow positionals.
func leaseFlags(w io.Writer, name, usage string) *flag.FlagSet {
	fs := flag.NewFlagSet("pkg "+name, flag.ContinueOnError)
	fs.SetOutput(w)
	fs.Usage = func() {
		fmt.Fprintf(w, "Usage: ailang pkg %s %s\n\nFlags:\n", name, usage)
		fs.PrintDefaults()
	}
	return fs
}

// parseLeaseArgs parses interleaved flags; help returns (nil, flag.ErrHelp).
func parseLeaseArgs(fs *flag.FlagSet, args []string, maxPos int) ([]string, error) {
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) > maxPos {
		return nil, fmt.Errorf("unexpected arguments %q (try `ailang %s --help`)", pos[maxPos:], fs.Name())
	}
	return pos, nil
}

func helpOK(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

func leaseAgent(flagVal string) string {
	if a := strings.TrimSpace(flagVal); a != "" {
		return a
	}
	return strings.TrimSpace(config.AgentID())
}

// resolveLeasePackage turns <pkg-dir-or-name> into the package's directory
// and name. An existing path resolves to its nearest enclosing ailang.toml;
// otherwise a vendor/name is looked up in this checkout.
func resolveLeasePackage(arg string) (string, string, error) {
	if arg == "" {
		arg = "."
	}
	var dir string
	var err error
	if _, sErr := os.Stat(arg); sErr == nil {
		dir, err = pkg.OwningPackage(arg)
	} else if strings.Count(arg, "/") == 1 && !strings.HasPrefix(arg, ".") {
		dir, err = pkg.FindPackageDir(".", arg)
	} else {
		return "", "", fmt.Errorf("%s is neither a directory nor a vendor/name package", arg)
	}
	if err != nil {
		return "", "", err
	}
	m, err := pkg.LoadManifest(dir)
	if err != nil {
		return "", "", err
	}
	return dir, m.Package.Name, nil
}

func runPkgClaim(w io.Writer, args []string) error {
	fs := leaseFlags(w, "claim", "[<pkg-dir-or-name>] [--agent ID] [--ttl 2h]\n\nClaim a package of this checkout for one agent. A live lease of another agent\nrefuses, naming the holder and expiry; your own lease is renewed; an expired\none is taken over, and the takeover is printed.")
	agentFlag := fs.String("agent", "", leaseAgentHelp)
	ttl := fs.Duration("ttl", pkg.DefaultLeaseTTL, "how long the lease lasts")
	pos, err := parseLeaseArgs(fs, args, 1)
	if err != nil {
		return helpOK(err)
	}
	agent := leaseAgent(*agentFlag)
	if agent == "" {
		return errors.New("pkg claim needs an agent ID: pass --agent ID or set AILANG_AGENT_ID")
	}
	dir, name, err := resolveLeasePackage(first(pos))
	if err != nil {
		return err
	}
	store, err := pkg.LeaseStoreForPackage(dir)
	if err != nil {
		return err
	}
	res, err := store.Claim(name, dir, agent, *ttl)
	if err != nil {
		return err
	}
	if d := res.Displaced; d != nil {
		fmt.Fprintf(w, "%s took over %s from %s (its lease expired at %s)\n", yellow("!"), name, d.Agent, d.ExpiresAt.Format(time.RFC3339))
	}
	verb := "claimed"
	if res.Renewed {
		verb = "renewed"
	}
	fmt.Fprintf(w, "%s %s for %s until %s (%s)\n", verb, name, agent, res.Lease.ExpiresAt.Format(time.RFC3339), dir)
	return nil
}

func runPkgRelease(w io.Writer, args []string) error {
	fs := leaseFlags(w, "release", "[<pkg-dir-or-name>] [--agent ID]\n\nRelease your lease on a package. Releasing another agent's lease refuses.")
	agentFlag := fs.String("agent", "", leaseAgentHelp)
	pos, err := parseLeaseArgs(fs, args, 1)
	if err != nil {
		return helpOK(err)
	}
	agent := leaseAgent(*agentFlag)
	if agent == "" {
		return errors.New("pkg release needs an agent ID: pass --agent ID or set AILANG_AGENT_ID")
	}
	dir, name, err := resolveLeasePackage(first(pos))
	if err != nil {
		return err
	}
	store, err := pkg.LeaseStoreForPackage(dir)
	if err != nil {
		return err
	}
	if _, err := store.Release(name, agent); err != nil {
		return err
	}
	fmt.Fprintf(w, "released %s (%s)\n", name, agent)
	return nil
}

// leaseJSON is one row of `pkg claims --json`.
type leaseJSON struct {
	pkg.Lease
	Live bool `json:"live"`
}

func runPkgClaims(w io.Writer, args []string) error {
	fs := leaseFlags(w, "claims", "[--json] [<dir>]\n\nList the leases of the checkout holding <dir> (default: the current directory),\nlive and expired.")
	asJSON := fs.Bool("json", false, "print JSON")
	pos, err := parseLeaseArgs(fs, args, 1)
	if err != nil {
		return helpOK(err)
	}
	dir := first(pos)
	if dir == "" {
		dir = "."
	}
	store, err := pkg.LeaseStoreForPackage(dir)
	if err != nil {
		return err
	}
	leases, err := store.List()
	if err != nil {
		return err
	}
	now := time.Now()
	if *asJSON {
		rows := make([]leaseJSON, 0, len(leases))
		for _, l := range leases {
			rows = append(rows, leaseJSON{Lease: l, Live: l.LiveAt(now)})
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	if len(leases) == 0 {
		fmt.Fprintln(w, "no leases in this checkout")
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PACKAGE\tAGENT\tEXPIRES\tSTATUS\tDIR")
	for _, l := range leases {
		status := "live"
		if !l.LiveAt(now) {
			status = "expired"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", l.Package, l.Agent, l.ExpiresAt.Format(time.RFC3339), status, l.PackageDir)
	}
	return tw.Flush()
}

func runPkgCommit(w io.Writer, args []string) error {
	fs := leaseFlags(w, "commit", "-m <msg> [--agent ID] [<pkg-dir>]\n\nCommit exactly what the package owns: its directory minus every nested package\n(`git commit -- <pkgdir> ':(exclude)<nested>'...`). Other staged paths stay\nstaged. Refuses while another agent holds a live lease on the package. Stage\nnew files with `git add` first. No branch, merge or push. <pkg-dir> defaults\nto the nearest ailang.toml above the current directory.")
	msg := fs.String("m", "", "commit message (required)")
	agentFlag := fs.String("agent", "", leaseAgentHelp)
	pos, err := parseLeaseArgs(fs, args, 1)
	if err != nil {
		return helpOK(err)
	}
	if strings.TrimSpace(*msg) == "" {
		return errors.New("pkg commit needs a message: -m <msg>")
	}
	dir, name, err := resolveLeasePackage(first(pos))
	if err != nil {
		return err
	}
	store, err := pkg.LeaseStoreForPackage(dir)
	if err != nil {
		return err
	}
	agent := leaseAgent(*agentFlag)
	held, err := store.HeldByOther(name, agent)
	if err != nil {
		return err
	}
	if held != nil {
		return fmt.Errorf("pkg commit refused, nothing committed: %w", &pkg.LeaseHeldError{Lease: *held, Now: time.Now()})
	}
	out, err := pkg.GitCommitPackage(dir, *msg)
	if err != nil {
		return err
	}
	_, err = w.Write(out)
	return err
}

func first(pos []string) string {
	if len(pos) == 0 {
		return ""
	}
	return pos[0]
}
