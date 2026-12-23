package riglease_test

import (
	"context"
	"errors"
	"testing"

	"github.com/sunholo-data/ailang/pkg/riglease"
)

type fakeAcquirer struct {
	acquireCalls int
	lastOpts     riglease.AcquireOptions
	released     bool
	children     []int
}

func (f *fakeAcquirer) Acquire(_ context.Context, opts riglease.AcquireOptions) (bool, func(), error) {
	f.acquireCalls++
	f.lastOpts = opts
	return true, func() { f.released = true }, nil
}

func (f *fakeAcquirer) RegisterChild(pid int, _ string) {
	f.children = append(f.children, pid)
}

func TestAcquire_NilAcquirerFailsLoudWithoutOptOut(t *testing.T) {
	riglease.RegisterAcquirer(nil)
	t.Cleanup(func() { riglease.RegisterAcquirer(nil) })

	held, rel, err := riglease.Acquire(context.Background(), riglease.AcquireOptions{})
	if !errors.Is(err, riglease.ErrNoRigLeaseAcquirer) {
		t.Fatalf("Acquire(nil acquirer) err = %v, want ErrNoRigLeaseAcquirer", err)
	}
	if held {
		t.Fatal("Acquire(nil acquirer) returned held=true, want false")
	}
	rel() // must be nil-safe
}

func TestAcquire_NoRigLeaseOptOutSucceedsWithoutAcquirer(t *testing.T) {
	riglease.RegisterAcquirer(nil)
	t.Cleanup(func() { riglease.RegisterAcquirer(nil) })

	held, rel, err := riglease.Acquire(context.Background(), riglease.AcquireOptions{NoRigLease: true})
	if err != nil || !held {
		t.Fatalf("Acquire(NoRigLease=true) = (%v, %v), want (true, nil)", held, err)
	}
	rel()
}

func TestAcquire_DelegatesToRegisteredAcquirerAndRegistersChildren(t *testing.T) {
	f := &fakeAcquirer{}
	riglease.RegisterAcquirer(f)
	t.Cleanup(func() { riglease.RegisterAcquirer(nil) })

	held, rel, err := riglease.Acquire(context.Background(), riglease.AcquireOptions{Wait: true, Requester: "eval-suite"})
	if err != nil || !held {
		t.Fatalf("Acquire = (%v, %v), want (true, nil)", held, err)
	}
	if f.acquireCalls != 1 || !f.lastOpts.Wait || f.lastOpts.Requester != "eval-suite" {
		t.Fatalf("unexpected acquire call: calls=%d opts=%+v", f.acquireCalls, f.lastOpts)
	}
	riglease.RegisterChild(4242, "/usr/bin/opencode")
	if len(f.children) != 1 || f.children[0] != 4242 {
		t.Fatalf("RegisterChild recorded %v, want [4242]", f.children)
	}
	rel()
	if !f.released {
		t.Fatal("release callback was not invoked")
	}
}
