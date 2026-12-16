package mission

// The Anthropic usage read is SHARED across the fleet: one process asks the endpoint per
// cache window and every other process reads its answer.
//
// Measured 2026-12-16: every mission LaunchAgent carries RunAtLoad, so after a boot seven
// missions ran `ailang mission quota --over` inside 22 seconds (08:43:24–08:43:46 local).
// The cache was a plain file with no lock, so all of them missed it at once and each
// called /api/oauth/usage — twice, because a 429 on the login credential fell through to
// CLAUDE_CODE_OAUTH_TOKEN and asked again. Failures other than 429 (401, 403, timeouts)
// were not cached at all, so a broken credential re-hit the endpoint, and re-paid the
// `claude -p /usage` fallback, on every fire of every mission and every quorum seat.
// The endpoint answered with a one-hour Retry-After penalty (rate_limit_error).
//
// So: a cross-process lock (mkdir, the portable primitive internal/riglock and the ledger
// lock use) around "re-read the cache, else ask once, then write", and EVERY outcome is
// cached — a success for anthropicQuotaCacheTTL, a failure for the same TTL or for the
// endpoint's Retry-After, whichever is longer. A process that cannot get the lock in time
// reports unknown rather than adding a second caller.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	// anthropicQuotaCacheTTL is how long any reading — success or failure — is shared.
	anthropicQuotaCacheTTL = 5 * time.Minute
	// anthropicMaxRetryAfter caps how long a 429 keeps the fleet away from the endpoint.
	anthropicMaxRetryAfter = 1 * time.Hour
)

// Lock timings are vars so tests can shorten them.
var (
	// anthropicQuotaLockWait covers the holder's whole budget (two 5s endpoint reads) with
	// room to spare. Waiting that long is never slower than the read this process would
	// otherwise have made itself. (It once also covered a 30s `claude -p /usage` fallback,
	// removed 2026-12-16: see observeAnthropicQuotaUncached.)
	anthropicQuotaLockWait = 45 * time.Second
	// anthropicQuotaLockStale is when a lock is presumed left by a killed process.
	anthropicQuotaLockStale = 2 * time.Minute
	anthropicQuotaLockPoll  = 250 * time.Millisecond
)

// anthropicQuotaCachePath is a var so tests can redirect it into t.TempDir().
var anthropicQuotaCachePath = func() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ailang", "state", "anthropic-quota-cache.json")
}

type anthropicQuotaCache struct {
	Observation AnthropicQuotaObservation `json:"observation"`
	CachedAt    time.Time                 `json:"cached_at"`
	ValidUntil  time.Time                 `json:"valid_until"`
}

func readAnthropicQuotaCache(now time.Time) (AnthropicQuotaObservation, bool) {
	p := anthropicQuotaCachePath()
	if p == "" {
		return AnthropicQuotaObservation{}, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return AnthropicQuotaObservation{}, false
	}
	var c anthropicQuotaCache
	if json.Unmarshal(data, &c) != nil || !now.Before(c.ValidUntil) {
		return AnthropicQuotaObservation{}, false
	}
	// Re-evaluate enforcement in case AILANG_ANTHROPIC_RATION changed for this process.
	c.Observation.Enforced = AnthropicRationEnabled()
	if c.Observation.State == "unknown" {
		// Say that this is a shared failure, not a fresh one: an operator re-running
		// `mission quota` must not think each run asked the endpoint again.
		c.Observation.Reason += fmt.Sprintf(" [cached %s; the endpoint is not asked again before %s]",
			c.CachedAt.UTC().Format("15:04:05Z"), c.ValidUntil.UTC().Format("15:04:05Z"))
	}
	return c.Observation, true
}

func writeAnthropicQuotaCache(o AnthropicQuotaObservation, now, validUntil time.Time) {
	p := anthropicQuotaCachePath()
	if p == "" || !validUntil.After(now) {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	data, err := json.Marshal(anthropicQuotaCache{
		Observation: o,
		CachedAt:    now,
		ValidUntil:  validUntil,
	})
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, p)
	}
}

// anthropicQuotaCacheUntil is how long an observation is shared: the TTL, or the
// endpoint's Retry-After when that is longer.
func anthropicQuotaCacheUntil(o AnthropicQuotaObservation, now time.Time) time.Time {
	if o.retryAfter > anthropicQuotaCacheTTL {
		return now.Add(o.retryAfter)
	}
	return now.Add(anthropicQuotaCacheTTL)
}

// lockAnthropicQuotaRead makes this process the fleet's one reader for this window.
//
// It returns exactly one of:
//   - hit=true: another process finished a reading while we waited; use `cached`.
//   - release!=nil: we hold the lock; read the endpoint, write the cache, then release.
//   - neither: the lock stayed held past anthropicQuotaLockWait; report unknown.
//
// When the lock cannot be created for a reason other than "someone holds it" (no home,
// unwritable state dir) there is nobody to share with, and the read proceeds unlocked.
func lockAnthropicQuotaRead(now time.Time) (release func(), cached AnthropicQuotaObservation, hit bool) {
	unlocked := func() {}
	cachePath := anthropicQuotaCachePath()
	if cachePath == "" {
		return unlocked, AnthropicQuotaObservation{}, false
	}
	lock := cachePath + ".lock"
	if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
		return unlocked, AnthropicQuotaObservation{}, false
	}
	deadline := time.Now().Add(anthropicQuotaLockWait)
	for {
		err := os.Mkdir(lock, 0o700)
		if err == nil {
			// A holder may have written the cache between our miss and our acquire.
			if c, ok := readAnthropicQuotaCache(now); ok {
				_ = os.Remove(lock)
				return nil, c, true
			}
			return func() { _ = os.Remove(lock) }, AnthropicQuotaObservation{}, false
		}
		if !errors.Is(err, fs.ErrExist) {
			return unlocked, AnthropicQuotaObservation{}, false
		}
		if fi, serr := os.Stat(lock); serr == nil && time.Since(fi.ModTime()) > anthropicQuotaLockStale {
			_ = os.Remove(lock) // left by a killed reader
			continue
		}
		if c, ok := readAnthropicQuotaCache(now); ok {
			return nil, c, true
		}
		if time.Now().After(deadline) {
			return nil, AnthropicQuotaObservation{}, false
		}
		time.Sleep(anthropicQuotaLockPoll)
	}
}
