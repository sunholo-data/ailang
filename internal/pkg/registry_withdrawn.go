package pkg

import (
	"fmt"
	"io"
	"sync"
)

// VersionWithdrawn looks a version up in the registry index and reports whether
// it is hidden or removed. The index is read once per client.
func (rc *RegistryClient) VersionWithdrawn(name, version string) (StatusChange, bool, error) {
	index := rc.indexCache
	if index == nil {
		var err error
		if index, err = rc.FetchIndex(); err != nil {
			return StatusChange{}, false, err
		}
	}
	change, ok := index.WithdrawnVersion(name, version)
	return change, ok, nil
}

var withdrawnWarned sync.Map // name@version, so one command says it once

// WarnIfWithdrawn tells the user that a version they already depend on is
// hidden or removed.
func (rc *RegistryClient) WarnIfWithdrawn(w io.Writer, name, version string) error {
	change, ok, err := rc.VersionWithdrawn(name, version)
	if err != nil || !ok {
		return err
	}
	if _, said := withdrawnWarned.LoadOrStore(rc.BaseURL+" "+name+"@"+version, true); !said {
		fmt.Fprintf(w, "warning: %s\n", change.Describe(name, version))
	}
	return nil
}

// WarnWithdrawnPackages checks what a lock names against the registry. Packages
// in the local cache keep compiling, so this is where their users learn of it.
func (rc *RegistryClient) WarnWithdrawnPackages(w io.Writer, locked []LockedPackage) {
	if RefuseIfConfined("reading the registry index") != nil {
		return
	}
	for _, p := range locked {
		if p.Source != "registry" {
			continue
		}
		if err := rc.WarnIfWithdrawn(w, p.Name, p.Version); err != nil {
			fmt.Fprintf(w, "note: could not check for hidden or removed versions: %v\n", err)
			return
		}
	}
}

// notFoundError explains a missing tarball: removed, or never there.
func (rc *RegistryClient) notFoundError(name, version string) error {
	if change, ok, err := rc.VersionWithdrawn(name, version); err == nil && ok {
		return fmt.Errorf("%s\nChoose another version; 'ailang pkg info %s' lists them", change.Describe(name, version), name)
	}
	return fmt.Errorf("package %s@%s not found in registry", name, version)
}
