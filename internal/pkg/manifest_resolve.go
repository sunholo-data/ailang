package pkg

import (
	"fmt"
	"sort"
)

// Dependency resolution modes (M-PKG-PARALLEL-AGENTS C2, ruling D2: opt-in).
//
// A path dependency normally builds from the sibling's live source, so an agent
// mid-edit in that sibling breaks every dependent. With "checkpoint" the
// dependent builds from the sibling's last published checkpoint instead (an
// immutable snapshot that passed its own check), recorded in ailang.lock.
const (
	ResolveLive       = "live"
	ResolveCheckpoint = "checkpoint"
)

// WorkspaceResolution is the [workspace-resolution] table:
//
//	[workspace-resolution]
//	default = "checkpoint"   # every path dependency, unless it says otherwise
type WorkspaceResolution struct {
	Default string `toml:"default"`
}

// DependencyResolve returns how the named dependency resolves: its own
// resolve key, else the workspace default for a path dependency, else live.
// Registry and git dependencies are immutable already and always "live".
func (m *PackageManifest) DependencyResolve(name string) string {
	dep, ok := m.Dependencies[name]
	if !ok || dep.Path == "" {
		return ResolveLive
	}
	if dep.Resolve != "" {
		return dep.Resolve
	}
	if m.WorkspaceResolution.Default != "" {
		return m.WorkspaceResolution.Default
	}
	return ResolveLive
}

// CheckpointDependencies lists the dependencies that resolve to a checkpoint,
// sorted for deterministic output.
func (m *PackageManifest) CheckpointDependencies() []string {
	var out []string
	for name := range m.Dependencies {
		if m.DependencyResolve(name) == ResolveCheckpoint {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func validResolve(v string) bool { return v == ResolveLive || v == ResolveCheckpoint }

func (m *PackageManifest) validateResolution() error {
	if d := m.WorkspaceResolution.Default; d != "" && !validResolve(d) {
		return fmt.Errorf("[workspace-resolution].default = %q: must be %q or %q", d, ResolveLive, ResolveCheckpoint)
	}
	names := make([]string, 0, len(m.Dependencies))
	for name := range m.Dependencies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		dep := m.Dependencies[name]
		if dep.Resolve == "" {
			continue
		}
		if !validResolve(dep.Resolve) {
			return fmt.Errorf("dependency %q: resolve = %q: must be %q or %q", name, dep.Resolve, ResolveLive, ResolveCheckpoint)
		}
		if dep.Path == "" {
			return fmt.Errorf("dependency %q: resolve may be set on only a path dependency; a registry or git dependency is already immutable — remove the resolve key", name)
		}
	}
	return nil
}
