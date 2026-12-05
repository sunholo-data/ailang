package main

// pkgLeaseSubcommands are the lease verbs of `ailang pkg`
// (M-PKG-PARALLEL-AGENTS C3): `claim`, `release`, `claims` and `commit`.
// None declares Authority: the lease store's write under ~/.ailang is gated
// in internal/pkg (ensureDir), so a confined agent with a provisioned
// AILANG_CHECKPOINT_ROOT can still claim.
func pkgLeaseSubcommands() []Command {
	return []Command{
		{
			Name:    "claim",
			Summary: "Lease a package of this checkout to one agent ([<pkg>] --agent ID [--ttl 2h])",
			Run:     pkgClaimCommand,
		},
		{
			Name:    "release",
			Summary: "Release your lease on a package ([<pkg>] --agent ID)",
			Run:     pkgReleaseCommand,
		},
		{
			Name:    "claims",
			Summary: "List this checkout's package leases ([--json] [<dir>])",
			Run:     pkgClaimsCommand,
		},
		{
			Name:    "commit",
			Summary: "Commit only what a package owns, honouring leases (-m <msg> [--agent ID] [<pkg-dir>])",
			Run:     pkgCommitCommand,
		},
	}
}
