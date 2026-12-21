package clikit

import (
	"fmt"
	"path/filepath"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/configdriven"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// ManifestSource pairs a parsed PackageManifest with the path of its ailang.toml.
type ManifestSource struct {
	Manifest *pkg.PackageManifest
	Path     string
}

// RegisterConfigDrivenProviders registers every [[ai_provider]] block across
// sources into registry (or ai.GlobalProviderRegistry when nil).
func RegisterConfigDrivenProviders(registry *ai.ProviderRegistry, sources []ManifestSource) error {
	if registry == nil {
		registry = ai.GlobalProviderRegistry
	}

	for _, src := range sources {
		if src.Manifest == nil {
			continue
		}
		absPath := src.Path
		if abs, err := filepath.Abs(absPath); err == nil {
			absPath = abs
		}

		for i := range src.Manifest.AIProviders {
			spec := &src.Manifest.AIProviders[i]
			provider := configdriven.New(spec)
			if err := registry.Register(spec.Name, provider, absPath); err != nil {
				return fmt.Errorf("failed to register [[ai_provider]] from %s: %w", absPath, err)
			}
		}
	}
	return nil
}

// LookupConfigDrivenProvider returns the registered config-driven provider for name, or nil.
func LookupConfigDrivenProvider(name string) ai.Provider {
	p, ok := ai.GlobalProviderRegistry.Lookup(name)
	if !ok {
		return nil
	}
	return p
}

// HarvestAndRegisterFromDir scans ailang.toml in dir and its lockfile deps for [[ai_provider]] blocks.
func HarvestAndRegisterFromDir(dir string) error {
	manifestDir := pkg.FindManifest(dir)
	if manifestDir == "" {
		return nil
	}

	rootManifest, err := pkg.LoadManifest(manifestDir)
	if err != nil {
		return nil
	}

	sources := []ManifestSource{{
		Manifest: rootManifest,
		Path:     filepath.Join(manifestDir, pkg.ManifestFile),
	}}

	if lf, err := pkg.LoadLockFile(manifestDir); err == nil {
		pkgLoader := pkg.NewPackageLoader(lf, manifestDir)
		for depName := range rootManifest.Dependencies {
			depManifest, err := pkgLoader.LoadManifestByName(depName)
			if err != nil || depManifest == nil {
				continue
			}
			sources = append(sources, ManifestSource{
				Manifest: depManifest,
				Path:     fmt.Sprintf("%s@%s (transitive dep)", depManifest.Package.Name, depManifest.Package.Version),
			})
		}
	}

	return RegisterConfigDrivenProviders(nil, sources)
}
