package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/pkg"
)

// ImportedModule names one dependency module to read: its full
// `pkg/<vendor>/<name>/<module>` import path and its resolved source file
// (pkg.PackageLoader.ResolveImport), which identifies it among loaded modules.
type ImportedModule struct {
	ImportPath string
	File       string
}

// BuildImportedInterfacesJSON returns the interfaces of dependency modules AS
// THE CALLER'S BUILD SEES THEM (M-PKG-PARALLEL-AGENTS C7, `ailang pkg docs`),
// keyed by ImportPath.
//
// BuildCanonicalJSON type-checks a module as the root of its own package, which
// is right for publish but wrong for a dependency read from inside a dependent:
// a published package ships no lock, so the dependency's own imports cannot be
// resolved from its directory; and type-checking it from the dependent's
// directory makes it the dependent's module (the dependent's effect ceiling and
// its no-transitive-import rule, LDR006, then apply to the dependency's code).
//
// So this compiles what a dependent really compiles: a probe module that
// imports each requested module. The loader resolves them through the caller's
// flat lock, under each dependency's own package identity, exactly as in a
// real build, and the interfaces are read off the loaded set.
//
// The probe lives in a temporary package OUTSIDE the caller's checkout (the
// caller's manifest, and its lock with path dependencies made absolute). Writing
// it into the caller's directory would change that package's content hash under
// any other agent sharing the checkout.
func BuildImportedInterfacesJSON(ctx context.Context, callerRoot string, mods []ImportedModule) (map[string][]byte, error) {
	if len(mods) == 0 {
		return map[string][]byte{}, nil
	}
	tmp, err := os.MkdirTemp("", "ailang-docs-probe-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	manifest, err := pkg.LoadManifest(callerRoot)
	if err != nil {
		return nil, fmt.Errorf("not a package: %w", err)
	}
	if err := copyProbePackage(callerRoot, tmp); err != nil {
		return nil, err
	}

	var code strings.Builder
	fmt.Fprintf(&code, "module %s/ailang_docs_probe\n", manifest.Package.Name)
	for i, m := range mods {
		fmt.Fprintf(&code, "import %s as Probe%d\n", m.ImportPath, i)
	}
	probe := filepath.Join(tmp, "ailang_docs_probe.ail")
	if err := os.WriteFile(probe, []byte(code.String()), 0o644); err != nil {
		return nil, err
	}
	cfg := Config{DryLink: true, RelaxModules: true, PackageDir: tmp}
	result, err := RunWithContext(ctx, cfg, Source{Code: code.String(), Filename: probe})
	if err != nil {
		return nil, err
	}
	if len(result.Errors) > 0 {
		return nil, errors.Join(result.Errors...)
	}

	byFile := make(map[string]string, len(mods))
	for _, m := range mods {
		abs, aErr := filepath.Abs(m.File)
		if aErr != nil {
			return nil, aErr
		}
		byFile[abs] = m.ImportPath
	}
	out := make(map[string][]byte, len(mods))
	for _, lm := range result.Modules {
		if lm == nil || lm.File == nil || lm.Iface == nil {
			continue
		}
		abs, aErr := filepath.Abs(lm.File.Path)
		if aErr != nil {
			continue
		}
		importPath, ok := byFile[abs]
		if !ok {
			continue
		}
		// Identity is the module the file declares, as in BuildCanonicalJSON.
		if lm.File.Module != nil && lm.File.Module.Path != "" {
			lm.Iface.Module = lm.File.Module.Path
		}
		js, jErr := lm.Iface.ToNormalizedJSON()
		if jErr != nil {
			return nil, jErr
		}
		out[importPath] = js
	}
	for _, m := range mods {
		if _, ok := out[m.ImportPath]; !ok {
			return nil, fmt.Errorf("%s was not among the modules the probe loaded", m.ImportPath)
		}
	}
	return out, nil
}

// copyProbePackage writes the caller's manifest and lock into dir. Relative path
// dependencies in the lock are rewritten to absolute paths so they still name
// the caller's siblings (the loader honours an absolute locked path).
func copyProbePackage(callerRoot, dir string) error {
	toml, err := os.ReadFile(filepath.Join(callerRoot, pkg.ManifestFile))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, pkg.ManifestFile), toml, 0o644); err != nil {
		return err
	}
	lf, err := pkg.LoadLockFile(callerRoot)
	if err != nil {
		return err
	}
	for i := range lf.Packages {
		p := &lf.Packages[i]
		if p.Source == "path" && p.Path != "" && !filepath.IsAbs(filepath.FromSlash(p.Path)) {
			p.Path = filepath.ToSlash(filepath.Join(callerRoot, filepath.FromSlash(p.Path)))
		}
	}
	return lf.Save(dir)
}
