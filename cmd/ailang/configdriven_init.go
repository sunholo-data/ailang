package main

import (
	"github.com/sunholo-data/ailang/internal/clikit"
	"github.com/sunholo-data/ailang/pkg/ai"
)

type ManifestSource = clikit.ManifestSource

func RegisterConfigDrivenProviders(registry *ai.ProviderRegistry, sources []ManifestSource) error {
	return clikit.RegisterConfigDrivenProviders(registry, sources)
}

func LookupConfigDrivenProvider(name string) ai.Provider {
	return clikit.LookupConfigDrivenProvider(name)
}

func HarvestAndRegisterFromDir(dir string) error {
	return clikit.HarvestAndRegisterFromDir(dir)
}
