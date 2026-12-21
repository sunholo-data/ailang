package main

import (
	"flag"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/clikit"
	"github.com/sunholo-data/ailang/internal/iface"
)

type routingFlagSet = clikit.RoutingFlagSet
type routingFlagValues = clikit.RoutingFlagValues

func registerRoutingFlags(fs *flag.FlagSet) *routingFlagSet {
	return clikit.RegisterRoutingFlags(fs)
}

func buildRoutingPolicy(provider, fallback, require, prefer, maxPrice string, allowRouting bool) (*ai.AIRoutingPolicy, error) {
	return clikit.BuildRoutingPolicy(provider, fallback, require, prefer, maxPrice, allowRouting)
}

func resolveRoutingPolicy(values routingFlagValues, programIface *iface.Iface, entry string) (*ai.AIRoutingPolicy, error) {
	return clikit.ResolveRoutingPolicy(values, programIface, entry)
}

func DetermineDeclaredAIMode(programIface *iface.Iface, entry string) string {
	return clikit.DetermineDeclaredAIMode(programIface, entry)
}
