package mission

// Anthropic subscription quota, read from the same endpoint the Claude Code UI reads.
//
// Until now `anthropic` was the fleet's loudest blind spot: the token ledger counted what
// WE spent (1.38M tokens on the long window, 2026-09-08) but had no capacity to pace it
// against, so every report said `capacity-unknown — UNRATIONED`. That is not a missing
// probe; it is a missing NUMBER, and the number exists — GET /api/oauth/usage returns the
// provider's own utilisation percentage and reset time for both windows.
//
// This reader is deliberately shaped like codex_quota.go rather than ollama_quota.go: the
// response carries `resets_at`, so the existing percentage pacing applies unchanged and no
// capacity has to be inferred, invented or configured. Ollama is the one provider that
// still cannot do this, because its gauge has no reset.
//
// ENFORCEMENT IS ON BY DEFAULT (Mark, attended 2026-09-08). AILANG_ANTHROPIC_RATION=0 is an
// attended operator's escape hatch for one process, not a fleet setting.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
)

// anthropicUsageURL is the endpoint behind the UI's usage display.
const anthropicUsageURL = "https://api.anthropic.com/api/oauth/usage"

// anthropicUsageUserAgent identifies the client to /api/oauth/usage.
// Measured 2026-12-08: Anthropic returns HTTP 429 (rate_limit_error) to Go's default
// "Go-http-client/1.1" User-Agent while admitting "claude-code/..." requests.
const anthropicUsageUserAgent = "claude-code/2.1.339"

// anthropicKeychainService is where Claude Code stores its OAuth credential on macOS.
const anthropicKeychainService = "Claude Code-credentials"

// AnthropicQuotaObservation is provider-reported subscription utilisation.
//
// It reuses CodexQuotaWindow so that one pacing rule, and one set of tests, govern every
// provider that reports a percentage against a window with a reset.
type AnthropicQuotaObservation struct {
	State      string             `json:"state"`
	Reason     string             `json:"reason"`
	ObservedAt time.Time          `json:"observed_at,omitempty"`
	Source     string             `json:"source,omitempty"`
	Enforced   bool               `json:"enforced"`
	Windows    []CodexQuotaWindow `json:"windows,omitempty"`

	// rateLimited marks an HTTP 429, and retryAfter is the endpoint's Retry-After (0 when
	// absent). Neither is serialised: the cache's valid_until already carries the window.
	rateLimited bool
	retryAfter  time.Duration
}

// Blocked reports whether new Anthropic routing should be refused.
//
// An observation that is over ration but NOT enforced is reported and admitted. The state
// still says "over" — the number must not be laundered into "ok" just because nothing acts
// on it yet, or the ruling would be taken on a false reading.
func (o AnthropicQuotaObservation) Blocked() bool {
	if !o.Enforced {
		return false
	}
	return o.State != "ok"
}

// AnthropicRationEnabled reports whether the Anthropic ration gates routing.
//
// Default ON (Mark, attended 2026-09-08: "really I just want it standard on everything").
// The ration paces UNATTENDED mission loops so ATTENDED sessions keep headroom, so the
// provider is the wrong place to make it opt-in — a bucket nobody paces is exactly the
// state that let ollama run at five times its ration for sixteen hours.
//
// It was briefly written opt-in on the fear that gating Anthropic would wedge the fleet,
// since that is where the controller lives. That fear was wrong twice over: the controller
// walks CONTROLLER_FALLBACK to a cheaper rung on an over-ration verdict, and when nothing
// is left the existing "NO usable controller" refusal is the pause D-4 asks for — announced
// once per episode, zero tokens beyond probes.
//
// AILANG_ANTHROPIC_RATION=0 opts out for one process. It is an escape hatch for an attended
// operator, not a fleet setting; unset means rationed.
func AnthropicRationEnabled() bool { return config.AnthropicRation() }

// anthropicOAuthTokens returns the subscription OAuth tokens to try against the usage
// endpoint, in order, or nil when there is no credential.
//
// ORDER: the login credential (keychain or ~/.claude/.credentials.json, whichever expires
// later) FIRST, CLAUDE_CODE_OAUTH_TOKEN SECOND. It used to be the other way round, and that
// one ordering is why the loops could not have a credential of their own:
//
//   - Measured 2026-09-22: a `claude setup-token` token authenticates for inference but is
//     FORBIDDEN from the usage endpoint (HTTP 403). Preferred, it overrode a working login
//     read with an unreadable bucket, which `mission quota --over` blocks by policy.
//   - Measured 2026-10-07: without one, the loops' `claude` used the keychain login, whose
//     refresh token is shared with every other session on the account. A remote session
//     (no keychain access, so it refreshes ~/.claude/.credentials.json) rotated it, and the
//     keychain copy died: "OAuth session expired and could not be refreshed" on every fire
//     for 16 hours while `claude` worked fine in the operator's own shell.
//
// So the loops now run inference on a setup-token in CLAUDE_CODE_OAUTH_TOKEN, which no other
// session refreshes, and this reader keeps reading USAGE with the login credential. The env
// token stays a fallback for cloud containers, where it is the only credential there is.
//
// The keychain read is bounded: `security` prompts on a locked keychain, and an unbounded
// prompt inside a launchd fire would hang the whole iteration. launchd jobs have keychain
// access and plain shells often do not, which is why this resolves at RUN time in the
// mission fire rather than being captured into config by a human session.
func anthropicOAuthTokens(ctx context.Context) []string {
	env, envSet := config.ClaudeCodeOAuthToken()
	// LookupEnv semantics: an explicitly EMPTY CLAUDE_CODE_OAUTH_TOKEN means "no credential"
	// and must not fall through to the keychain. That is the same seam OLLAMA_API_KEY=""
	// gives the Ollama reader, and without it a test — or an operator trying to observe the
	// unauthenticated path — silently gets the login keychain and a verdict that depends on
	// the real account's live quota.
	if envSet && env == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	keychain, _ := exec.CommandContext(ctx, "security", "find-generic-password",
		"-s", anthropicKeychainService, "-w").Output()
	var file []byte
	if p := anthropicCredentialsFile(); p != "" {
		file, _ = os.ReadFile(p)
	}
	login, expiry := freshestClaudeCredential(keychain, file)
	// Record the stored token's expiry so a STALE credential can be named as such. Claude
	// Code refreshes its access token in memory and does not always write the fresh one
	// back, so a stored blob can go stale while the app keeps working (2026-09-22: the
	// keychain's expiresAt was seven days old). Reading the file as well and taking the
	// later expiry is what fixed that (2026-10-01).
	lastKeychainExpiry = expiry
	lastLoginCredentialMissing = login == ""
	return orderAnthropicTokens(login, env)
}

// orderAnthropicTokens is the pure ordering behind anthropicOAuthTokens: login first, env
// second, empties and a duplicate dropped.
func orderAnthropicTokens(login, env string) []string {
	var out []string
	if login != "" {
		out = append(out, login)
	}
	if env != "" && env != login {
		out = append(out, env)
	}
	return out
}

// anthropicCredentialsFile is the file Claude Code keeps its OAuth credential in alongside
// (or instead of) the keychain. A var so tests can point it at a fixture.
var anthropicCredentialsFile = func() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", ".credentials.json")
}

// freshestClaudeCredential parses Claude Code credential blobs (keychain, file) and returns
// the access token with the LATEST expiry, plus that expiry (0 when unknown). Unparsable or
// empty blobs are skipped; a blanked record (empty token) never wins.
func freshestClaudeCredential(blobs ...[]byte) (string, int64) {
	var best string
	var bestExp int64
	for _, b := range blobs {
		var cred struct {
			ClaudeAIOauth struct {
				AccessToken string `json:"accessToken"`
				ExpiresAt   int64  `json:"expiresAt"`
			} `json:"claudeAiOauth"`
			AccessToken string `json:"accessToken"`
		}
		if len(b) == 0 || json.Unmarshal(b, &cred) != nil {
			continue
		}
		tok, exp := cred.ClaudeAIOauth.AccessToken, cred.ClaudeAIOauth.ExpiresAt
		if tok == "" {
			tok, exp = cred.AccessToken, 0
		}
		if tok == "" {
			continue
		}
		if best == "" || exp > bestExp {
			best, bestExp = tok, exp
		}
	}
	return best, bestExp
}

// lastKeychainExpiry is the expiry (unix millis) of the access token most
// recently read from the keychain, or 0 when it was unset or the token came from
// the environment. It exists only to turn a bare HTTP 401 into a sentence an
// operator can act on; it is never used to decide whether to make the call,
// because a clock skew must not be able to suppress a reading that would work.
var lastKeychainExpiry int64

// lastLoginCredentialMissing is true when the most recent anthropicOAuthTokens found no
// login credential — the keychain read was denied or blank AND ~/.claude/.credentials.json
// held no access token. Like lastKeychainExpiry it only names a failure; it never decides.
// Measured 2026-12-16: the file's accessToken and refreshToken were both empty strings
// (expiresAt 0) and the keychain read was denied (rc=36), so the "login first" ordering
// had nothing to try and only the loops' setup-token reached the endpoint.
var lastLoginCredentialMissing bool

// keychainTokenStaleness returns a human clause when the stored token has
// expired, and "" otherwise.
func keychainTokenStaleness(now time.Time) string {
	if lastKeychainExpiry <= 0 {
		return ""
	}
	exp := time.UnixMilli(lastKeychainExpiry)
	if !exp.Before(now) {
		return ""
	}
	return fmt.Sprintf(" — the keychain access token EXPIRED %s (%s ago); "+
		"Claude Code refreshes in memory without writing back, so re-authenticate it "+
		"(the stored refreshToken is not used by this reader)",
		exp.UTC().Format("2006-01-02"), now.Sub(exp).Round(time.Hour))
}

// ObserveAnthropicQuota makes at most one bounded usage-only read per cache window for the
// whole fleet. It never makes an inference call.
//
// Every outcome is cached (anthropic_quota_cache.go): a reading for anthropicQuotaCacheTTL,
// a failure for that TTL or the endpoint's Retry-After, whichever is longer. Concurrent
// processes serialise on a lock and take the holder's answer instead of asking again.
func ObserveAnthropicQuota(now time.Time) AnthropicQuotaObservation {
	if cached, ok := readAnthropicQuotaCache(now); ok {
		return cached
	}
	release, cached, hit := lockAnthropicQuotaRead(now)
	if hit {
		return cached
	}
	if release == nil {
		return AnthropicQuotaObservation{
			State:      "unknown",
			ObservedAt: now,
			Source:     anthropicUsageURL,
			Enforced:   AnthropicRationEnabled(),
			Reason: fmt.Sprintf("another process held the Anthropic usage read for over %s and wrote no reading; "+
				"this process did not call the endpoint (one reader per cache window)", anthropicQuotaLockWait),
		}
	}
	defer release()
	o := anthropicQuotaRead(now)
	writeAnthropicQuotaCache(o, now, anthropicQuotaCacheUntil(o, now))
	return o
}

// anthropicQuotaRead is the uncached read; a var so tests can count calls to it.
var anthropicQuotaRead = observeAnthropicQuotaUncached

// observeAnthropicQuotaUncached is the read itself: the endpoint, then the CLI.
func observeAnthropicQuotaUncached(now time.Time) AnthropicQuotaObservation {
	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	tokens := anthropicOAuthTokens(context.Background())
	o := observeAnthropicQuotaWith(tokens, now, client)
	if o.State != "unknown" {
		return o
	}
	if lastLoginCredentialMissing && len(tokens) > 0 {
		o.Reason += "; no login credential was readable (keychain denied or blank, ~/.claude/.credentials.json " +
			"has no access token), so only CLAUDE_CODE_OAUTH_TOKEN was tried — re-run `claude /login` on this machine"
	}
	// FALL BACK TO THE CLI when the endpoint could not be read.
	//
	// Every credential route to the HTTP endpoint has failed in a different way
	// (see anthropic_usage_cli.go for the measurements), and the consequence was a
	// week of routing away from the fleet's largest allocation. `claude -p /usage`
	// carries its own live credential — the same one that makes `claude -p` work for
	// inference — so it answers when the endpoint cannot.
	//
	// Second, not first, only because it is slower: the endpoint returns in ~5s and
	// the CLI takes tens of seconds. The result is cached either way, so a failing CLI
	// costs the fleet once per window, not once per mission fire.
	windows, err := anthropicCLIUsage(context.Background(), now)
	if err != nil {
		o.Reason += fmt.Sprintf("; CLI fallback also failed (%v)", err)
		return o
	}
	o.Windows = windows
	o.Source = "claude -p /usage"
	o.State = "ok"
	o.Reason = "subscription usage read from `claude -p /usage` (the HTTP endpoint was unreadable)"
	o.rateLimited, o.retryAfter = false, 0
	evaluateAnthropicQuota(&o, now)
	return o
}

// ObserveAnthropicQuotaWithToken reads the usage endpoint with ONE token: no login
// keychain, no `claude -p /usage` fallback and no shared cache. It is the cloud job's
// reader, where the env token is the only credential there is, each job is its own
// container, and the CLI fallback would cost ~30s per job for nothing (measured
// 2026-11-25: under a setup-token the CLI prints only its session-cost summary, and
// the endpoint answers a setup-token with HTTP 403).
func ObserveAnthropicQuotaWithToken(token string, now time.Time) AnthropicQuotaObservation {
	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return observeAnthropicQuota(token, now, client)
}

// observeAnthropicQuotaWith tries each token in order and returns the first reading that is
// not "unknown". When every token fails, the reasons are joined so the log names both the
// login failure (say, a stale 401) and the env-token one (say, a setup-token's 403).
//
// A 429 STOPS the walk. The endpoint is telling the caller to go away for Retry-After;
// asking again with the next token is one more request inside the penalty window. On
// 2026-12-16 a probe from a second session, fourteen minutes later, landed in the SAME
// window (Retry-After counted down to the same instant, 10:03:06Z), so another credential
// cannot be assumed to escape it.
func observeAnthropicQuotaWith(tokens []string, now time.Time, client *http.Client) AnthropicQuotaObservation {
	if len(tokens) == 0 {
		return observeAnthropicQuota("", now, client)
	}
	var first AnthropicQuotaObservation
	var reasons []string
	for i, tok := range tokens {
		o := observeAnthropicQuota(tok, now, client)
		if o.State != "unknown" {
			return o
		}
		if i == 0 {
			first = o
		}
		reasons = append(reasons, o.Reason)
		if o.rateLimited {
			first.rateLimited, first.retryAfter = true, o.retryAfter
			if i < len(tokens)-1 {
				reasons[len(reasons)-1] += " — not retried with the next credential inside the penalty window"
			}
			break
		}
	}
	first.Reason = strings.Join(reasons, "; then with CLAUDE_CODE_OAUTH_TOKEN: ")
	return first
}

// parseRetryAfter reads a Retry-After header as delta-seconds or an HTTP-date, returning
// whole seconds from now. A missing, unparsable or non-positive value is not a window.
func parseRetryAfter(v string, now time.Time) (int, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return secs, secs > 0
	}
	if t, err := http.ParseTime(v); err == nil {
		secs := int(t.Sub(now).Seconds())
		return secs, secs > 0
	}
	return 0, false
}

func observeAnthropicQuota(token string, now time.Time, client *http.Client) AnthropicQuotaObservation {
	o := AnthropicQuotaObservation{
		State:      "unknown",
		Reason:     "Anthropic subscription usage unavailable",
		ObservedAt: now,
		Source:     anthropicUsageURL,
		Enforced:   AnthropicRationEnabled(),
	}
	if token == "" {
		o.Reason = "no Anthropic OAuth credential (CLAUDE_CODE_OAUTH_TOKEN or login keychain); cannot read subscription usage"
		return o
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, anthropicUsageURL, nil)
	if err != nil {
		return o
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("User-Agent", anthropicUsageUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		o.Reason = "Anthropic usage request failed or timed out"
		return o
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests {
			// The CALLER (ObserveAnthropicQuota) caches this for the Retry-After window;
			// writing it here as well used to let the cloud reader drop a cache file
			// nobody reads, and hid the CLI fallback's outcome from the shared copy.
			o.rateLimited = true
			if secs, ok := parseRetryAfter(resp.Header.Get("Retry-After"), now); ok {
				o.retryAfter = min(time.Duration(secs)*time.Second, anthropicMaxRetryAfter)
				o.Reason = fmt.Sprintf("Anthropic usage endpoint returned HTTP 429 (Retry-After %ds)%s", secs, keychainTokenStaleness(now))
				return o
			}
		}
		o.Reason = fmt.Sprintf("Anthropic usage endpoint returned HTTP %d%s", resp.StatusCode,
			keychainTokenStaleness(now))
		return o
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		o.Reason = "Anthropic usage response unreadable or exceeds 1 MiB"
		return o
	}
	parsed := parseAnthropicUsage(data, now)
	parsed.Source = o.Source
	parsed.Enforced = o.Enforced
	if len(parsed.Windows) == 0 {
		return parsed
	}
	evaluateAnthropicQuota(&parsed, now)
	return parsed
}

// anthropicUsageBody is the subset of /api/oauth/usage this reader depends on.
//
// `limits` is the normalised array and is preferred; `five_hour`/`seven_day` are the older
// top-level objects and are the fallback. Both carry the same two numbers we need. Fields
// we do not use (spend, extra_usage, the scoped/experimental buckets) are ignored rather
// than rejected, so a new bucket appearing upstream does not turn into a fleet outage.
type anthropicUsageBody struct {
	FiveHour *anthropicWindowBody `json:"five_hour"`
	SevenDay *anthropicWindowBody `json:"seven_day"`
	Limits   []struct {
		Kind     string     `json:"kind"`
		Group    string     `json:"group"`
		Percent  *float64   `json:"percent"`
		Severity string     `json:"severity"`
		ResetsAt *time.Time `json:"resets_at"`
		Scope    *struct {
			Model *struct {
				DisplayName string `json:"display_name"`
			} `json:"model"`
		} `json:"scope"`
	} `json:"limits"`
}

type anthropicWindowBody struct {
	Utilization  *float64   `json:"utilization"`
	ResetsAt     *time.Time `json:"resets_at"`
	LockedReason *string    `json:"locked_reason"`
}

func parseAnthropicUsage(data []byte, now time.Time) AnthropicQuotaObservation {
	o := AnthropicQuotaObservation{
		State:      "unknown",
		Reason:     "unsupported or malformed Anthropic usage response",
		ObservedAt: now,
	}
	var body anthropicUsageBody
	if json.Unmarshal(data, &body) != nil {
		return o
	}

	// Prefer the normalised array. Only unscoped windows ration the fleet: a
	// `weekly_scoped` entry caps ONE model (Fable, 25% on 2026-09-08) and treating it as
	// the account limit would block every lane for a ceiling that binds one of them.
	for _, l := range body.Limits {
		if l.Percent == nil || l.ResetsAt == nil || l.Scope != nil {
			continue
		}
		var minutes int64
		switch l.Kind {
		case "session":
			minutes = 300
		case "weekly_all":
			minutes = 7 * 24 * 60
		default:
			continue
		}
		o.Windows = append(o.Windows, CodexQuotaWindow{
			UsedPercent: *l.Percent, WindowMinutes: minutes, ResetsAt: l.ResetsAt.UTC(),
		})
	}
	if len(o.Windows) == 0 {
		for _, w := range []struct {
			body    *anthropicWindowBody
			minutes int64
		}{{body.FiveHour, 300}, {body.SevenDay, 7 * 24 * 60}} {
			if w.body == nil || w.body.Utilization == nil || w.body.ResetsAt == nil {
				continue
			}
			o.Windows = append(o.Windows, CodexQuotaWindow{
				UsedPercent: *w.body.Utilization, WindowMinutes: w.minutes, ResetsAt: w.body.ResetsAt.UTC(),
			})
		}
	}
	if len(o.Windows) == 0 {
		o.Reason = "Anthropic usage response carried no usable window; new Anthropic routing not paced"
		return o
	}

	// A locked window is the provider saying no, whatever the percentage reads.
	for _, w := range []*anthropicWindowBody{body.FiveHour, body.SevenDay} {
		if w != nil && w.LockedReason != nil && *w.LockedReason != "" {
			o.State = "over"
			o.Reason = "Anthropic subscription window is locked: " + *w.LockedReason
			return o
		}
	}
	o.Reason = "provider-reported Anthropic utilisation recorded"
	return o
}

// evaluateAnthropicQuota applies the fleet ration to provider percentages.
//
// It delegates to the Codex evaluator so there is ONE pacing rule. Only the public reason
// is rewritten, because a report naming the wrong provider is how an operator ends up
// investigating the wrong bucket.
func evaluateAnthropicQuota(o *AnthropicQuotaObservation, now time.Time) {
	if o.State == "over" {
		return // a locked window is already decided
	}
	verdict := CodexQuotaObservation{ObservedAt: now, Windows: o.Windows}
	margin := StartMargin("anthropic")
	verdict.evaluateWithMargin(now, margin)
	o.State = verdict.State
	o.Windows = verdict.Windows
	switch {
	case o.State == "ok":
		o.Reason = "provider-reported Anthropic utilisation is within ration"
	case o.State == "expired":
		o.Reason = "Anthropic provider window expired; refresh required before routing"
	case verdict.HeadroomShort:
		o.Reason = strings.Replace(verdict.Reason, "Codex", "Anthropic", 1)
	default:
		o.Reason = "provider-reported Anthropic utilisation exceeds ration or exhausts a window"
	}
	if !o.Enforced && o.State != "ok" {
		o.Reason += " (NOT ENFORCED — AILANG_ANTHROPIC_RATION=0 is set for this process)"
	}
}
