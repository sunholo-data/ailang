package mission

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// isolateAnthropicQuotaCache points the shared cache (and its lock) into a temp dir,
// shortens the lock timings, and swaps the uncached read for `read`.
func isolateAnthropicQuotaCache(t *testing.T, read func(time.Time) AnthropicQuotaObservation) string {
	t.Helper()
	cacheFile := filepath.Join(t.TempDir(), "state", "anthropic-quota-cache.json")
	origPath, origRead := anthropicQuotaCachePath, anthropicQuotaRead
	origWait, origStale, origPoll := anthropicQuotaLockWait, anthropicQuotaLockStale, anthropicQuotaLockPoll
	anthropicQuotaCachePath = func() string { return cacheFile }
	anthropicQuotaRead = read
	anthropicQuotaLockWait, anthropicQuotaLockStale, anthropicQuotaLockPoll = 5*time.Second, time.Minute, 10*time.Millisecond
	t.Cleanup(func() {
		anthropicQuotaCachePath, anthropicQuotaRead = origPath, origRead
		anthropicQuotaLockWait, anthropicQuotaLockStale, anthropicQuotaLockPoll = origWait, origStale, origPoll
	})
	return cacheFile
}

func rateLimitedRead(calls *atomic.Int32, hold time.Duration) func(time.Time) AnthropicQuotaObservation {
	return func(now time.Time) AnthropicQuotaObservation {
		calls.Add(1)
		time.Sleep(hold)
		return AnthropicQuotaObservation{
			State: "unknown", ObservedAt: now, Enforced: true, rateLimited: true, retryAfter: time.Hour,
			Reason: "Anthropic usage endpoint returned HTTP 429 (Retry-After 3600s); CLI fallback also failed (x)",
		}
	}
}

// The 2026-12-16 boot: seven missions ran the reader inside 22 seconds and every one of
// them missed the cache and asked the endpoint. With the lock, exactly one asks.
func TestObserveAnthropicQuota_ConcurrentReadersAskTheEndpointOnce(t *testing.T) {
	var calls atomic.Int32
	isolateAnthropicQuotaCache(t, rateLimitedRead(&calls, 200*time.Millisecond))
	now := anthropicNow()

	var wg sync.WaitGroup
	results := make([]AnthropicQuotaObservation, 7)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = ObserveAnthropicQuota(now)
		}(i)
	}
	wg.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("endpoint read %d times by 7 concurrent readers, want 1", got)
	}
	for i, o := range results {
		if o.State != "unknown" || !strings.Contains(o.Reason, "HTTP 429") {
			t.Errorf("reader %d: state=%q reason=%q, want the shared 429 reading", i, o.State, o.Reason)
		}
	}
}

// A 429 keeps the fleet away for the whole Retry-After, and the cached copy carries the
// CLI fallback's outcome too (it used to be written before the fallback ran).
func TestObserveAnthropicQuota_RateLimitIsSharedForRetryAfter(t *testing.T) {
	var calls atomic.Int32
	isolateAnthropicQuotaCache(t, rateLimitedRead(&calls, 0))
	now := anthropicNow()

	ObserveAnthropicQuota(now)
	o := ObserveAnthropicQuota(now.Add(59 * time.Minute))
	if calls.Load() != 1 {
		t.Fatalf("read %d times inside the Retry-After window, want 1", calls.Load())
	}
	if !strings.Contains(o.Reason, "CLI fallback also failed") || !strings.Contains(o.Reason, "[cached ") {
		t.Errorf("cached reason = %q, want the CLI outcome and a cached marker", o.Reason)
	}
	ObserveAnthropicQuota(now.Add(61 * time.Minute))
	if calls.Load() != 2 {
		t.Errorf("read %d times after the window, want 2", calls.Load())
	}
}

// A non-429 failure (401, 403, timeout) is shared for the TTL instead of re-asked by
// every mission fire and every quorum seat.
func TestObserveAnthropicQuota_FailureIsSharedForTheTTL(t *testing.T) {
	var calls atomic.Int32
	isolateAnthropicQuotaCache(t, func(now time.Time) AnthropicQuotaObservation {
		calls.Add(1)
		return AnthropicQuotaObservation{State: "unknown", ObservedAt: now, Reason: "HTTP 403"}
	})
	now := anthropicNow()
	ObserveAnthropicQuota(now)
	ObserveAnthropicQuota(now.Add(anthropicQuotaCacheTTL - time.Second))
	if calls.Load() != 1 {
		t.Fatalf("read %d times inside the TTL, want 1", calls.Load())
	}
	ObserveAnthropicQuota(now.Add(anthropicQuotaCacheTTL + time.Second))
	if calls.Load() != 2 {
		t.Errorf("read %d times after the TTL, want 2", calls.Load())
	}
}

// A live lock that outlasts the wait yields unknown — never a second caller, never a guess.
func TestObserveAnthropicQuota_HeldLockIsUnknownNotASecondCaller(t *testing.T) {
	var calls atomic.Int32
	cacheFile := isolateAnthropicQuotaCache(t, rateLimitedRead(&calls, 0))
	anthropicQuotaLockWait = 100 * time.Millisecond
	if err := os.MkdirAll(cacheFile+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	o := ObserveAnthropicQuota(anthropicNow())
	if calls.Load() != 0 {
		t.Fatalf("read the endpoint while another process held the lock")
	}
	if o.State != "unknown" || !o.Blocked() || !strings.Contains(o.Reason, "did not call the endpoint") {
		t.Errorf("state=%q blocked=%v reason=%q, want an unknown that names the held lock", o.State, o.Blocked(), o.Reason)
	}
}

// A lock left by a killed reader is stolen, so one crash cannot blind the fleet.
func TestObserveAnthropicQuota_StaleLockIsStolen(t *testing.T) {
	var calls atomic.Int32
	cacheFile := isolateAnthropicQuotaCache(t, rateLimitedRead(&calls, 0))
	lock := cacheFile + ".lock"
	if err := os.MkdirAll(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * anthropicQuotaLockStale)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	ObserveAnthropicQuota(anthropicNow())
	if calls.Load() != 1 {
		t.Fatalf("read %d times past a stale lock, want 1", calls.Load())
	}
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Errorf("lock not released after the read: %v", err)
	}
}

// A 429 on the first credential must not be followed by a request with the second: that
// is one more hit inside the penalty window.
func TestObserveAnthropicQuotaWith_429StopsTheCredentialWalk(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	client := srv.Client()
	client.Transport = rewriteHost{base: srv.URL, rt: client.Transport}

	o := observeAnthropicQuotaWith([]string{"login", "setup"}, anthropicNow(), client)
	if hits.Load() != 1 {
		t.Fatalf("endpoint hit %d times after a 429, want 1", hits.Load())
	}
	if !o.rateLimited || o.retryAfter != time.Hour || o.State != "unknown" {
		t.Errorf("rateLimited=%v retryAfter=%s state=%q, want true / 1h / unknown", o.rateLimited, o.retryAfter, o.State)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 17, 4, 0, time.UTC)
	for _, c := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"2762", 2762, true},
		{" 3600 ", 3600, true},
		{"Wed, 16 Dec 2026 10:03:06 GMT", 2762, true},
		{"0", 0, false},
		{"", 0, false},
		{"soon", 0, false},
	} {
		got, ok := parseRetryAfter(c.in, now)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("parseRetryAfter(%q) = %d,%v want %d,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}
