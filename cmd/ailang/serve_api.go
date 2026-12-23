package main

import (
	apiservercli "github.com/sunholo-data/ailang/internal/apiserver/cli"
	"github.com/sunholo-data/ailang/internal/effects"
)

func serveAPICommand(args []string) error {
	return apiservercli.Run(args, func(effCtx *effects.EffContext, stub bool, model string, maxTokens int) error {
		return setupAIHandler(effCtx, aiSetup{Stub: stub, Model: model, MaxTokens: maxTokens}, nil, nil)
	})
}

func setupServeAPINetStream(effCtx *effects.EffContext, netDest *netDestFlags) error {
	return apiservercli.SetupNetStream(effCtx, &apiservercli.NetDestFlags{
		NetAllowDomains:      netDest.netAllowDomains,
		NetAllowPrivateCIDRs: netDest.netAllowPrivateCIDRs,
		NetAllowPrivateHosts: netDest.netAllowPrivateHosts,
		NetTimeout:           netDest.netTimeout,
		NetMaxBytes:          netDest.netMaxBytes,
		StreamAllowDomains:   netDest.streamAllowDomains,
	})
}

func initServeAPIStores(effCtx *effects.EffContext) {
	apiservercli.InitStores(effCtx)
}
