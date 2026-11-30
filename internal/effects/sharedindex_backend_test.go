package effects

import (
	"errors"
	"testing"
)

func TestSharedIndexWithoutRegistration(t *testing.T) {
	previous := sharedIndexOpener
	t.Cleanup(func() { sharedIndexOpener = previous })
	RegisterSharedIndexOpener(nil)
	if idx, err := OpenSharedIndex("index.db"); idx != nil || !errors.Is(err, ErrBackendNotRegistered) {
		t.Fatalf("got index %v, error %v", idx, err)
	}
}
