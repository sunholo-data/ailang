package effects

import "fmt"

// PersistentSharedIndex is an index whose owner must close it.
type PersistentSharedIndex interface {
	SharedIndex
	Close() error
}

// SharedIndexOpener opens a platform-backed index at path.
type SharedIndexOpener func(path string) (PersistentSharedIndex, error)

var sharedIndexOpener SharedIndexOpener

// RegisterSharedIndexOpener installs the platform opener during startup.
func RegisterSharedIndexOpener(open SharedIndexOpener) {
	sharedIndexOpener = open
}

func OpenSharedIndex(path string) (PersistentSharedIndex, error) {
	if sharedIndexOpener == nil {
		return nil, fmt.Errorf("SharedIndex: %w", ErrBackendNotRegistered)
	}
	return sharedIndexOpener(path)
}
