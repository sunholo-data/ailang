package pkg

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// HEAD names a package's current checkpoint. It advances only under
// HEAD.lock, so two overlapping `pkg checkpoint` runs (leases are advisory)
// cannot both read seq n and both write n+1: every published digest lands on
// one prev_digest chain in HEAD.log (TST-PKGPAR-25).

// CheckpointHead is one HEAD record.
type CheckpointHead struct {
	Seq        int    `json:"seq"`
	Digest     string `json:"checkpoint_digest"`
	PrevDigest string `json:"prev_digest,omitempty"`
	Agent      string `json:"agent,omitempty"`
	Time       string `json:"time"` // metadata only; never consulted for ordering
}

const (
	headFile    = "HEAD"
	headLogFile = "HEAD.log"
	headLock    = "HEAD.lock"
)

// Head returns the package's current checkpoint, or nil if it has none.
func (s *CheckpointStore) Head(pkgName string) (*CheckpointHead, error) {
	data, err := readFileShared(filepath.Join(s.PackageDir(pkgName), headFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var h CheckpointHead
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, fmt.Errorf("checkpoint HEAD of %s does not parse: %w", pkgName, err)
	}
	return &h, nil
}

// HeadDir is the store directory of the checkpoint HEAD names.
func (s *CheckpointStore) HeadDir(pkgName string, h *CheckpointHead) string {
	return filepath.Join(s.PackageDir(pkgName), digestDirName(h.Digest))
}

// History returns every HEAD record in seq order (oldest first).
func (s *CheckpointStore) History(pkgName string) ([]CheckpointHead, error) {
	f, err := openShared(filepath.Join(s.PackageDir(pkgName), headLogFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []CheckpointHead
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var h CheckpointHead
		if err := json.Unmarshal(sc.Bytes(), &h); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", headLogFile, len(out)+1, err)
		}
		out = append(out, h)
	}
	return out, sc.Err()
}

// advanceHead makes digest the package's HEAD unless it already is.
func (s *CheckpointStore) advanceHead(pkgName, digest, agent string) (bool, error) {
	dir := s.PackageDir(pkgName)
	unlock, err := s.lockHead(dir)
	if err != nil {
		return false, err
	}
	defer unlock()

	prev, err := s.Head(pkgName)
	if err != nil {
		return false, err
	}
	next := CheckpointHead{Seq: 1, Digest: digest, Agent: agent, Time: time.Now().UTC().Format(time.RFC3339Nano)}
	if prev != nil {
		if prev.Digest == digest {
			return false, nil
		}
		next.Seq, next.PrevDigest = prev.Seq+1, prev.Digest
	}
	line, err := json.Marshal(next)
	if err != nil {
		return false, err
	}
	// The log first: a crash between the two writes leaves a record HEAD does
	// not name yet, never a HEAD the history lacks.
	if err := appendLine(filepath.Join(dir, headLogFile), line); err != nil {
		return false, err
	}
	if err := writeFileAtomic(filepath.Join(dir, headFile), append(line, '\n'), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func appendLine(path string, line []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// lockHead takes HEAD.lock with O_CREATE|O_EXCL and bounded backoff. A lock
// still held at the timeout is reported with its age, never broken: a slow
// checkpoint and a crashed one look the same from here.
func (s *CheckpointStore) lockHead(dir string) (func(), error) {
	timeout := s.LockTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	path := filepath.Join(dir, headLock)
	deadline := time.Now().Add(timeout)
	wait := 2 * time.Millisecond
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "pid %d at %s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339))
			f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) && !windowsTransient(err) {
			return nil, fmt.Errorf("checkpoint HEAD lock: %w", err)
		}
		if time.Now().After(deadline) {
			if windowsTransient(err) {
				// Still denied at the deadline: report the denial, not a held lock.
				return nil, fmt.Errorf("checkpoint HEAD lock: %w", err)
			}
			age := "unknown age"
			if st, sErr := os.Stat(path); sErr == nil {
				age = "held for " + time.Since(st.ModTime()).Round(time.Second).String()
			}
			return nil, fmt.Errorf("checkpoint %s is %s (waited %s); another `ailang pkg checkpoint` may be running for this package — if none is, remove the lock file", path, age, timeout)
		}
		time.Sleep(wait)
		if wait < 100*time.Millisecond {
			wait *= 2
		}
	}
}
