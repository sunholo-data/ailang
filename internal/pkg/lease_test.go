package pkg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// M-PKG-PARALLEL-AGENTS Sprint 3, M6: package leases (C3, ruling D6).

func newTestLeases(t *testing.T) *LeaseStore {
	t.Helper()
	return &LeaseStore{Root: filepath.Join(t.TempDir(), "checkout", "leases")}
}

// clock is a settable time source for the store.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func TestLeaseClaimRefusesAnotherAgent(t *testing.T) {
	s := newTestLeases(t)
	res, err := s.Claim("demo/core", "/repo/core", "agent-a", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if res.Renewed || res.Displaced != nil || res.Lease.Agent != "agent-a" {
		t.Fatalf("first claim: %+v", res)
	}
	_, err = s.Claim("demo/core", "/repo/core", "agent-b", time.Hour)
	var held *LeaseHeldError
	if !errors.As(err, &held) {
		t.Fatalf("second agent's claim: want LeaseHeldError, got %v", err)
	}
	if !strings.Contains(err.Error(), "agent-a") || !strings.Contains(err.Error(), res.Lease.ExpiresAt.UTC().Format(time.RFC3339)) {
		t.Fatalf("refusal must name holder and expiry: %v", err)
	}
	got, err := s.Get("demo/core")
	if err != nil || got == nil || got.Agent != "agent-a" {
		t.Fatalf("lease after refusal: %+v %v", got, err)
	}
}

func TestLeaseSameAgentRenews(t *testing.T) {
	c := &clock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	s := newTestLeases(t)
	s.Now = c.Now
	first, err := s.Claim("demo/core", "/repo/core", "agent-a", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	c.Add(30 * time.Minute)
	again, err := s.Claim("demo/core", "/repo/core", "agent-a", 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Renewed || again.Displaced != nil {
		t.Fatalf("re-claim by the holder must renew: %+v", again)
	}
	if want := c.Now().Add(2 * time.Hour); !again.Lease.ExpiresAt.Equal(want) {
		t.Fatalf("renewed expiry %v, want %v", again.Lease.ExpiresAt, want)
	}
	if !again.Lease.AcquiredAt.Equal(first.Lease.AcquiredAt) {
		t.Fatalf("renewal must keep acquired_at: %v vs %v", again.Lease.AcquiredAt, first.Lease.AcquiredAt)
	}
}

func TestLeaseExpiryTakeoverIsReported(t *testing.T) {
	c := &clock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	s := newTestLeases(t)
	s.Now = c.Now
	if _, err := s.Claim("demo/core", "/repo/core", "agent-a", time.Hour); err != nil {
		t.Fatal(err)
	}
	c.Add(time.Hour + time.Second)
	res, err := s.Claim("demo/core", "/repo/core", "agent-b", time.Hour)
	if err != nil {
		t.Fatalf("takeover of an expired lease refused: %v", err)
	}
	if res.Displaced == nil || res.Displaced.Agent != "agent-a" || res.Renewed {
		t.Fatalf("takeover must report the displaced holder: %+v", res)
	}
	got, _ := s.Get("demo/core")
	if got == nil || got.Agent != "agent-b" || !got.LiveAt(c.Now()) {
		t.Fatalf("after takeover: %+v", got)
	}
	// The holder re-claiming its own expired lease is a fresh claim, not a
	// takeover: nobody is displaced.
	c.Add(2 * time.Hour)
	res, err = s.Claim("demo/core", "/repo/core", "agent-b", time.Hour)
	if err != nil || res.Displaced != nil {
		t.Fatalf("holder re-claiming its expired lease: %+v %v", res, err)
	}
}

func TestLeaseReleaseRules(t *testing.T) {
	s := newTestLeases(t)
	err := func() error { _, e := s.Release("demo/core", "agent-a"); return e }()
	if err == nil || !strings.Contains(err.Error(), "no lease") {
		t.Fatalf("release of no lease: %v", err)
	}
	if _, err := s.Claim("demo/core", "/repo/core", "agent-a", time.Hour); err != nil {
		t.Fatal(err)
	}
	_, err = s.Release("demo/core", "agent-b")
	var held *LeaseHeldError
	if !errors.As(err, &held) || !strings.Contains(err.Error(), "agent-a") {
		t.Fatalf("non-holder release: want refusal naming the holder, got %v", err)
	}
	if got, _ := s.Get("demo/core"); got == nil {
		t.Fatal("a refused release removed the lease")
	}
	rel, err := s.Release("demo/core", "agent-a")
	if err != nil || rel.Agent != "agent-a" {
		t.Fatalf("holder release: %+v %v", rel, err)
	}
	if got, _ := s.Get("demo/core"); got != nil {
		t.Fatalf("lease survived release: %+v", got)
	}
}

// Eight agents claim one package at once: exactly one wins, the rest are
// refused naming the winner.
func TestLeaseConcurrentClaimsOneWinner(t *testing.T) {
	for round := 0; round < 8; round++ {
		s := newTestLeases(t)
		winners := claimConcurrently(t, s, 8)
		if len(winners) != 1 {
			t.Fatalf("round %d: %d winners %v, want exactly 1", round, len(winners), winners)
		}
	}
}

// Eight agents race to take over one expired lease: exactly one wins.
func TestLeaseConcurrentTakeoverOneWinner(t *testing.T) {
	for round := 0; round < 8; round++ {
		c := &clock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
		s := newTestLeases(t)
		s.Now = c.Now
		if _, err := s.Claim("demo/core", "/repo/core", "stale", time.Minute); err != nil {
			t.Fatal(err)
		}
		c.Add(2 * time.Minute)
		winners := claimConcurrently(t, s, 8)
		if len(winners) != 1 {
			t.Fatalf("round %d: %d takeover winners %v, want exactly 1", round, len(winners), winners)
		}
		got, err := s.Get("demo/core")
		if err != nil || got == nil || got.Agent != winners[0] {
			t.Fatalf("round %d: stored holder %+v (%v), winner %s", round, got, err, winners[0])
		}
	}
}

func claimConcurrently(t *testing.T, s *LeaseStore, n int) []string {
	t.Helper()
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners []string
		start   = make(chan struct{})
	)
	for i := 0; i < n; i++ {
		agent := fmt.Sprintf("agent-%d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := s.Claim("demo/core", "/repo/core", agent, time.Hour)
			var held *LeaseHeldError
			switch {
			case err == nil:
				mu.Lock()
				winners = append(winners, agent)
				mu.Unlock()
			case errors.As(err, &held):
			default:
				t.Errorf("%s: unexpected error %v", agent, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	return winners
}

func TestLeaseListAndStatus(t *testing.T) {
	c := &clock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	s := newTestLeases(t)
	s.Now = c.Now
	if _, err := s.Claim("demo/core", "/repo/core", "agent-a", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim("demo/app", "/repo/app", "agent-b", time.Hour); err != nil {
		t.Fatal(err)
	}
	c.Add(2 * time.Minute)
	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Package != "demo/app" || got[1].Package != "demo/core" {
		t.Fatalf("list: %+v", got)
	}
	if !got[0].LiveAt(c.Now()) || got[1].LiveAt(c.Now()) {
		t.Fatalf("live/expired status wrong: %+v", got)
	}
	if got[0].PackageDir != "/repo/app" {
		t.Fatalf("package_dir not recorded: %+v", got[0])
	}
}

func TestLeaseListEmptyStore(t *testing.T) {
	got, err := newTestLeases(t).List()
	if err != nil || len(got) != 0 {
		t.Fatalf("empty store: %v %v", got, err)
	}
}

func TestLeaseRejectsBadNames(t *testing.T) {
	s := newTestLeases(t)
	for _, name := range []string{"core", "../x", "a/../b", "a/b/c", "a/", "/b", `a\b`, "a/.."} {
		if _, err := s.Claim(name, "/repo", "agent-a", time.Hour); err == nil {
			t.Errorf("Claim(%q) accepted a malformed package name", name)
		}
	}
	if _, err := s.Claim("demo/core", "/repo", "", time.Hour); err == nil {
		t.Error("Claim accepted an empty agent")
	}
	if _, err := s.Claim("demo/core", "/repo", "agent-a", 0); err == nil {
		t.Error("Claim accepted a zero TTL")
	}
}

// The store is keyed by the checkout ID under AILANG_CHECKPOINT_ROOT, beside
// the checkpoint store, and never inside the package.
func TestLeaseStoreForPackageLayout(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AILANG_CHECKPOINT_ROOT", root)
	pkgDir := t.TempDir()
	s, err := LeaseStoreForPackage(pkgDir)
	if err != nil {
		t.Fatal(err)
	}
	id, err := CheckoutID(pkgDir)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, id, "leases")
	if filepath.ToSlash(s.Root) != filepath.ToSlash(want) {
		t.Fatalf("lease root %s, want %s", s.Root, want)
	}
	if _, err := s.Claim("demo/core", pkgDir, "agent-a", time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(want, "demo", "core.json")); err != nil {
		t.Fatalf("lease file not at <root>/<checkout-id>/leases/<vendor>/<name>.json: %v", err)
	}
}
