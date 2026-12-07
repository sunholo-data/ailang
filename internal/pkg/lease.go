package pkg

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Package leases (M-PKG-PARALLEL-AGENTS C3, ruling D6: a file store beside
// the checkpoint store). A lease is an advisory record that one agent owns
// one package of one checkout for a while; `ailang pkg commit` and the
// PreToolUse hook template honour it, nothing inside the compiler does.
//
// Layout: <checkpoints root>/<checkout-id>/leases/<vendor>/<name>.json
//
//	<name>.json        the lease record (created with O_CREATE|O_EXCL)
//	<name>.json.lock   held while a claim or release reads and rewrites it
//
// Every transition — claim, renew, takeover, release — runs under the
// package's lock file, so a takeover of an expired lease has exactly one
// winner: the second taker re-reads under the lock and finds a live lease.
// Without that lock, "rename the expired record away, then create" loses to
// ABA: a slow taker that read the expired record could rename away the live
// lease a faster taker had just written. A lease created on a vacant path is
// still an O_EXCL create, so even a hand-deleted lock file cannot produce
// two holders. Like HEAD.lock, a lock still held at the timeout is reported
// with its age, never broken.
//
// The store sits outside the repo and every package (never hashed, never
// committed), keyed by the same checkout ID as checkpoints: a lease is a
// fact about one checkout.

// LeaseSchema identifies a lease record.
const LeaseSchema = "ailang.lease/v1"

// DefaultLeaseTTL is how long a claim lasts when no --ttl is given.
const DefaultLeaseTTL = 2 * time.Hour

const leasesDirName = "leases"

// Lease is one lease record.
type Lease struct {
	Schema     string    `json:"schema"`
	Package    string    `json:"package"`
	PackageDir string    `json:"package_dir,omitempty"`
	Agent      string    `json:"agent"`
	AcquiredAt time.Time `json:"acquired_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	TTL        string    `json:"ttl"`
}

// LiveAt reports whether the lease is still in force at now.
func (l *Lease) LiveAt(now time.Time) bool { return now.Before(l.ExpiresAt) }

// LeaseHeldError is the refusal when another agent holds the lease.
type LeaseHeldError struct {
	Lease Lease
	Now   time.Time
}

func (e *LeaseHeldError) Error() string {
	return fmt.Sprintf("%s is leased to %s until %s (%s left); ask that agent to release it (`ailang pkg release %s --agent %s`) or wait for it to expire",
		e.Lease.Package, e.Lease.Agent, e.Lease.ExpiresAt.UTC().Format(time.RFC3339),
		e.Lease.ExpiresAt.Sub(e.Now).Round(time.Second), e.Lease.Package, e.Lease.Agent)
}

// LeaseStore is one checkout's leases: Root is <root>/<checkout-id>/leases.
type LeaseStore struct {
	Root string
	// LockTimeout bounds the wait for a package's lease lock; zero means 10s.
	LockTimeout time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// LeaseStoreForPackage returns the lease store of the checkout holding pkgDir.
func LeaseStoreForPackage(pkgDir string) (*LeaseStore, error) {
	cs, err := StoreForPackage(pkgDir)
	if err != nil {
		return nil, err
	}
	return &LeaseStore{Root: filepath.Join(cs.Root, leasesDirName)}, nil
}

// LeaseClaim reports what Claim did.
type LeaseClaim struct {
	Lease     Lease
	Renewed   bool   // the agent already held it; the expiry moved
	Displaced *Lease // an expired lease of another agent, taken over
}

func (s *LeaseStore) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// checkLeaseName refuses anything but vendor/name: the name becomes a path.
func checkLeaseName(pkgName string) error {
	parts := strings.Split(pkgName, "/")
	if len(parts) != 2 {
		return fmt.Errorf("lease: package name must be vendor/name, got %q", pkgName)
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, `\:`) || strings.HasPrefix(p, ".") {
			return fmt.Errorf("lease: package name must be vendor/name, got %q", pkgName)
		}
	}
	return nil
}

func (s *LeaseStore) path(pkgName string) string {
	return filepath.Join(s.Root, filepath.FromSlash(pkgName)+".json")
}

// Claim takes, renews or takes over pkgName's lease for agent. A live lease
// of another agent refuses with *LeaseHeldError.
func (s *LeaseStore) Claim(pkgName, pkgDir, agent string, ttl time.Duration) (*LeaseClaim, error) {
	if err := checkLeaseName(pkgName); err != nil {
		return nil, err
	}
	if strings.TrimSpace(agent) == "" {
		return nil, errors.New("lease: an agent ID is required (--agent or AILANG_AGENT_ID)")
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("lease: ttl must be positive, got %s", ttl)
	}
	path := s.path(pkgName)
	if err := ensureDir(filepath.Dir(path), "writing a package lease", OperatorRemedy); err != nil {
		return nil, err
	}
	unlock, err := s.lock(path)
	if err != nil {
		return nil, err
	}
	defer unlock()

	now := s.now()
	cur, err := readLease(path)
	if err != nil {
		return nil, err
	}
	next := Lease{Schema: LeaseSchema, Package: pkgName, PackageDir: pkgDir, Agent: agent,
		AcquiredAt: now, ExpiresAt: now.Add(ttl), TTL: ttl.String()}
	res := &LeaseClaim{Lease: next}
	if cur != nil {
		switch {
		case cur.Agent == agent && cur.LiveAt(now):
			next.AcquiredAt = cur.AcquiredAt
			res.Lease, res.Renewed = next, true
			return res, writeLeaseFile(path, next, false)
		case cur.LiveAt(now):
			return nil, &LeaseHeldError{Lease: *cur, Now: now}
		case cur.Agent != agent:
			res.Displaced = cur
		}
		// Expired: drop the record and claim the vacancy below. The lock
		// makes the remove-then-create one step for every other claimant.
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("lease: removing the expired lease of %s: %w", pkgName, err)
		}
	}
	if err := writeLeaseFile(path, next, true); err != nil {
		if errors.Is(err, fs.ErrExist) {
			// Only a claimant that bypassed the lock gets here; never two holders.
			if l, _ := readLease(path); l != nil {
				return nil, &LeaseHeldError{Lease: *l, Now: now}
			}
		}
		return nil, err
	}
	return res, nil
}

// Release removes agent's lease on pkgName. Releasing another agent's lease,
// live or expired, refuses with *LeaseHeldError; releasing none is an error.
func (s *LeaseStore) Release(pkgName, agent string) (*Lease, error) {
	if err := checkLeaseName(pkgName); err != nil {
		return nil, err
	}
	path := s.path(pkgName)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no lease on %s in this checkout (see `ailang pkg claims`)", pkgName)
	}
	if err := ensureDir(filepath.Dir(path), "releasing a package lease", OperatorRemedy); err != nil {
		return nil, err
	}
	unlock, err := s.lock(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	cur, err := readLease(path)
	if err != nil {
		return nil, err
	}
	if cur == nil {
		return nil, fmt.Errorf("no lease on %s in this checkout (see `ailang pkg claims`)", pkgName)
	}
	if cur.Agent != agent {
		return nil, &LeaseHeldError{Lease: *cur, Now: s.now()}
	}
	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("lease: release %s: %w", pkgName, err)
	}
	return cur, nil
}

// Get returns pkgName's lease record, live or expired, or nil if none.
func (s *LeaseStore) Get(pkgName string) (*Lease, error) {
	if err := checkLeaseName(pkgName); err != nil {
		return nil, err
	}
	return readLease(s.path(pkgName))
}

// HeldByOther returns the live lease on pkgName when an agent other than
// agent holds it (an empty agent is never the holder), else nil.
func (s *LeaseStore) HeldByOther(pkgName, agent string) (*Lease, error) {
	l, err := s.Get(pkgName)
	if err != nil || l == nil {
		return nil, err
	}
	if l.LiveAt(s.now()) && (agent == "" || l.Agent != agent) {
		return l, nil
	}
	return nil, nil
}

// List returns every lease record of the checkout, live and expired, sorted
// by package. Only <vendor>/<name>.json files carrying LeaseSchema count.
func (s *LeaseStore) List() ([]Lease, error) {
	vendors, err := os.ReadDir(s.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Lease
	for _, v := range vendors {
		if !v.IsDir() || strings.HasPrefix(v.Name(), ".") {
			continue
		}
		files, err := os.ReadDir(filepath.Join(s.Root, v.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.IsDir() || strings.HasPrefix(f.Name(), ".") || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			l, err := readLease(filepath.Join(s.Root, v.Name(), f.Name()))
			if err != nil {
				return nil, err
			}
			if l != nil {
				out = append(out, *l)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Package < out[j].Package })
	return out, nil
}

// readLease reads a lease record, or nil if there is none. A record is
// created with O_EXCL and then written, so a reader can catch it empty or
// half-written for a moment: that is retried briefly before it is an error.
func readLease(path string) (*Lease, error) {
	var lastErr error
	for i := 0; i < 20; i++ {
		data, err := readFileShared(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var l Lease
		if err := json.Unmarshal(data, &l); err == nil {
			if l.Schema != LeaseSchema {
				return nil, fmt.Errorf("lease %s: schema %q, want %q", path, l.Schema, LeaseSchema)
			}
			return &l, nil
		} else {
			lastErr = err
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil, fmt.Errorf("lease %s does not parse: %w", path, lastErr)
}

// writeLeaseFile writes a record: exclusive=true is the O_CREATE|O_EXCL claim
// of a vacant path; false replaces the holder's own record atomically.
func writeLeaseFile(path string, l Lease, exclusive bool) error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if !exclusive {
		return writeFileAtomic(path, data, 0o644)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = os.Remove(path)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		_ = os.Remove(path)
		return err
	}
	return f.Close()
}

// lock takes <path>.lock with O_CREATE|O_EXCL and bounded backoff (the
// lockHead pattern). A lock still held at the timeout is reported with its
// age, never broken.
func (s *LeaseStore) lock(path string) (func(), error) {
	timeout := s.LockTimeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	lockPath := path + ".lock"
	deadline := time.Now().Add(timeout)
	wait := time.Millisecond
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "pid %d at %s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339))
			f.Close()
			return func() { _ = os.Remove(lockPath) }, nil
		}
		if !errors.Is(err, fs.ErrExist) && !windowsTransient(err) {
			return nil, fmt.Errorf("lease lock: %w", err)
		}
		if time.Now().After(deadline) {
			if windowsTransient(err) {
				// Still denied at the deadline: report the denial, not a held lock.
				return nil, fmt.Errorf("lease lock: %w", err)
			}
			age := "unknown age"
			if st, sErr := os.Stat(lockPath); sErr == nil {
				age = "held for " + time.Since(st.ModTime()).Round(time.Second).String()
			}
			return nil, fmt.Errorf("lease lock %s is %s (waited %s); another `ailang pkg claim` or `release` may be running — if none is, remove the lock file", lockPath, age, timeout)
		}
		time.Sleep(wait)
		if wait < 50*time.Millisecond {
			wait *= 2
		}
	}
}
