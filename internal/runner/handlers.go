package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/policy"
)

// EnvFlags contains all environment-related command-line flags.
type EnvFlags struct {
	AllowEnv         string
	AllowEnvFile     string
	Env              string
	EnvSnapshot      string
	WriteEnvSnapshot string
}

// EnvFlagError is a malformed or unreadable --env* flag. The single-file run
// path prints it and exits 1; the batch path treats it as fatal for the whole
// run rather than as a per-item failure (it is the same flag for every item).
type EnvFlagError struct {
	Msg string
}

func (e *EnvFlagError) Error() string { return e.Msg }

// SetupEnvContext configures the effect context with environment variable
// settings. Returns exit=true if the program should stop (after writing a
// snapshot with --write-env-snapshot); a non-nil error is an *EnvFlagError.
func SetupEnvContext(effCtx *effects.EffContext, flags EnvFlags) (exit bool, err error) {
	// 1. Override env vars with --env KEY=VALUE,FOO=bar
	if flags.Env != "" {
		for _, pair := range strings.Split(flags.Env, ",") {
			parts := strings.SplitN(pair, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				value := strings.TrimSpace(parts[1])
				effCtx.EnvSnapshot[key] = value
			} else {
				return false, &EnvFlagError{Msg: fmt.Sprintf("invalid --env format '%s' (expected KEY=VALUE)", pair)}
			}
		}
	}

	// 2. Load snapshot from JSON file with --env-snapshot
	if flags.EnvSnapshot != "" {
		snapshotData, err := os.ReadFile(flags.EnvSnapshot)
		if err != nil {
			return false, &EnvFlagError{Msg: fmt.Sprintf("cannot read snapshot file '%s': %v", flags.EnvSnapshot, err)}
		}
		var snapshot map[string]string
		if err := json.Unmarshal(snapshotData, &snapshot); err != nil {
			return false, &EnvFlagError{Msg: fmt.Sprintf("invalid snapshot JSON in '%s': %v", flags.EnvSnapshot, err)}
		}
		// Replace snapshot with loaded data
		effCtx.EnvSnapshot = snapshot
	}

	// 3. Set allowlist with --allow-env KEY1,KEY2
	if flags.AllowEnv != "" {
		allowlist := []string{}
		for _, key := range strings.Split(flags.AllowEnv, ",") {
			key = strings.TrimSpace(key)
			if key != "" {
				allowlist = append(allowlist, key)
			}
		}
		effCtx.EnvAllowlist = allowlist
	}

	// 4. Load allowlist from file with --allow-env-file
	if flags.AllowEnvFile != "" {
		allowlistData, err := os.ReadFile(flags.AllowEnvFile)
		if err != nil {
			return false, &EnvFlagError{Msg: fmt.Sprintf("cannot read allowlist file '%s': %v", flags.AllowEnvFile, err)}
		}
		allowlist := []string{}
		for _, line := range strings.Split(string(allowlistData), "\n") {
			line = strings.TrimSpace(line)
			// Skip empty lines and comments
			if line != "" && !strings.HasPrefix(line, "#") {
				allowlist = append(allowlist, line)
			}
		}
		effCtx.EnvAllowlist = allowlist
	}

	// 5. Write snapshot and exit with --write-env-snapshot
	if flags.WriteEnvSnapshot != "" {
		snapshotJSON, err := json.MarshalIndent(effCtx.EnvSnapshot, "", "  ")
		if err != nil {
			return false, &EnvFlagError{Msg: fmt.Sprintf("cannot marshal snapshot: %v", err)}
		}
		if err := os.WriteFile(flags.WriteEnvSnapshot, snapshotJSON, 0644); err != nil {
			return false, &EnvFlagError{Msg: fmt.Sprintf("cannot write snapshot file '%s': %v", flags.WriteEnvSnapshot, err)}
		}
		fmt.Printf("%s Environment snapshot written to %s\n", green("✓"), flags.WriteEnvSnapshot)
		return true, nil // Signal to exit
	}

	return false, nil // Continue execution
}

// NetOptions are the `--net-*` flags.
type NetOptions struct {
	AllowHTTP         bool
	AllowDomains      string
	AllowLocalhost    bool
	AllowMetadata     bool
	AllowPrivateCIDRs string // --net-allow-private-cidrs; "" = AILANG_NET_ALLOW_PRIVATE_CIDRS
	AllowPrivateHosts string // --net-allow-private-hosts; "" = AILANG_NET_ALLOW_PRIVATE_HOSTS
	Timeout           string
	MaxBytes          string // --net-max-bytes; "" = AILANG_NET_MAX_BYTES, else the 5 MB default
}

// StreamOptions are the `--stream-*` flags.
type StreamOptions struct {
	AllowHTTP      bool
	AllowDomains   string
	AllowLocalhost bool
	MaxMessage     string // --stream-max-message; "" = the 1MB default
	IdleTimeout    string // --stream-idle-timeout; "" = the 60s default
	MaxDuration    string // --stream-max-duration; "" = the 5m default
}

// ParseStreamDuration parses --stream-idle-timeout or --stream-max-duration:
// a positive Go duration (e.g. 10m, 1h). Zero, negative, or malformed is an error.
func ParseStreamDuration(flagName, text string) (time.Duration, error) {
	d, err := time.ParseDuration(text)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q: %w", flagName, text, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %q", flagName, text)
	}
	return d, nil
}

// ParseStreamMaxMessage parses --stream-max-message: a positive byte size
// (config.ParseByteSize spellings, e.g. 256KB, 4MB). It caps one Stream
// message in both directions. Zero, negative or malformed is an error — a
// safety cap never falls back.
func ParseStreamMaxMessage(text string) (int64, error) {
	n, err := config.ParseByteSize(text)
	if err != nil {
		return 0, fmt.Errorf("--stream-max-message: %w", err)
	}
	if n < 1 {
		return 0, fmt.Errorf("--stream-max-message must be positive, got %q", text)
	}
	return n, nil
}

// SetupFSLimit resolves the FS read cap: the --fs-max-bytes flag text, else
// AILANG_FS_MAX_BYTES, else unbounded (D-C). A malformed value is an error —
// a safety cap never falls back (M-V1-MEMORY-FOOTPRINT M3).
func SetupFSLimit(effCtx *effects.EffContext, flag string) error {
	if flag != "" {
		n, err := config.ParseByteSize(flag)
		if err != nil {
			return fmt.Errorf("--fs-max-bytes: %w", err)
		}
		effCtx.Env.FSMaxBytes = n
		return nil
	}
	n, _, err := config.FSMaxBytes()
	if err != nil {
		return err
	}
	effCtx.Env.FSMaxBytes = n
	return nil
}

// SetupNetLimit resolves the Net response-body cap: the --net-max-bytes flag
// text, else AILANG_NET_MAX_BYTES, else NewNetContext's 5 MB default. It caps
// each std/net and std/web response, which is buffered whole in memory; over
// the cap is BodyTooLarge(<cap>). Zero, negative or malformed is an error — a
// safety cap never falls back — and so is the flag without --caps Net, since a
// cap that silently does nothing is a false guarantee.
func SetupNetLimit(effCtx *effects.EffContext, flag string) error {
	if flag != "" {
		if !effCtx.HasCap("Net") {
			return fmt.Errorf("--net-max-bytes needs --caps Net")
		}
		n, err := config.ParseByteSize(flag)
		if err != nil {
			return fmt.Errorf("--net-max-bytes: %w", err)
		}
		if n < 1 {
			return fmt.Errorf("--net-max-bytes must be a positive size, got %q", flag)
		}
		setNetMaxBytes(effCtx, n)
		return nil
	}
	n, set, err := config.NetMaxBytes()
	if err != nil {
		return err
	}
	if set {
		setNetMaxBytes(effCtx, n)
	}
	return nil
}

func setNetMaxBytes(effCtx *effects.EffContext, n int64) {
	if effCtx.Net == nil {
		effCtx.Net = effects.NewNetContext()
	}
	effCtx.Net.MaxBytes = n
}

// ProcessOptions are the `--process-*` flags.
type ProcessOptions struct {
	AllowEnv  []string // nil inherits all, empty inherits none
	Timeout   string
	Allowlist string
	MaxOutput int64
}

// SetupSharedMemHandler initializes the SharedMem effect context if the capability is granted.
// SharedMem provides shared memory caching for semantic caching (M-DX15).
func SetupSharedMemHandler(effCtx *effects.EffContext) {
	if effCtx.HasCap("SharedMem") {
		// Initialize with in-memory cache (default)
		// Future: could add flags for Redis, memcached, etc.
		effCtx.SharedMem = effects.NewSharedMemContext(nil)
	}
}

// SetupNet is the ONE place the `--net-*` options reach the Net effect, for
// every command that grants Net from the CLI (run, run --batch, serve-api):
// destination rules, allowlist and timeout (SetupNetHandler), then the body
// cap (SetupNetLimit). serve-api used to set the Net fields by hand and so
// had no allowlist or timeout at all — a Net-granted route could reach any
// public host (Daneel, 2026-10-26).
func SetupNet(effCtx *effects.EffContext, opts NetOptions) error {
	if err := SetupNetHandler(effCtx, opts.AllowHTTP, opts.AllowDomains, opts.AllowLocalhost, opts.AllowMetadata, opts.Timeout); err != nil {
		return err
	}
	if err := SetupNetPrivateAllowlist(effCtx, opts.AllowPrivateCIDRs, opts.AllowPrivateHosts); err != nil {
		return err
	}
	return SetupNetLimit(effCtx, opts.MaxBytes)
}

// SetupNetPrivateAllowlist resolves and validates the operator private-CIDR
// and private-host allowlists (--net-allow-private-cidrs / --net-allow-private-hosts,
// falling back to AILANG_NET_ALLOW_PRIVATE_CIDRS / AILANG_NET_ALLOW_PRIVATE_HOSTS).
// Malformed entries fail startup loudly; cloud metadata, loopback, and link-local
// remain blocked in destinationPolicy.validateIP regardless of allowlist contents.
func SetupNetPrivateAllowlist(effCtx *effects.EffContext, cidrsFlag, hostsFlag string) error {
	cidrsRaw := strings.TrimSpace(cidrsFlag)
	cidrsSrc := "--net-allow-private-cidrs"
	if cidrsRaw == "" {
		cidrsRaw = config.NetAllowPrivateCIDRs()
		cidrsSrc = config.EnvNetAllowPrivateCIDRs
	}
	hostsRaw := strings.TrimSpace(hostsFlag)
	hostsSrc := "--net-allow-private-hosts"
	if hostsRaw == "" {
		hostsRaw = config.NetAllowPrivateHosts()
		hostsSrc = config.EnvNetAllowPrivateHosts
	}
	if !effCtx.HasCap("Net") {
		if strings.TrimSpace(cidrsFlag) != "" {
			return fmt.Errorf("--net-allow-private-cidrs needs --caps Net")
		}
		if strings.TrimSpace(hostsFlag) != "" {
			return fmt.Errorf("--net-allow-private-hosts needs --caps Net")
		}
		return nil
	}
	if effCtx.Net == nil {
		effCtx.Net = effects.NewNetContext()
	}
	if cidrsRaw != "" {
		for _, entry := range strings.Split(cidrsRaw, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if _, err := effects.ParsePrivateCIDR(entry); err != nil {
				return fmt.Errorf("%s: %w", cidrsSrc, err)
			}
			effCtx.Net.AllowedPrivateCIDRs = append(effCtx.Net.AllowedPrivateCIDRs, entry)
		}
	}
	if hostsRaw != "" {
		for _, entry := range strings.Split(hostsRaw, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			norm, err := effects.ParsePrivateHost(entry)
			if err != nil {
				return fmt.Errorf("%s: %w", hostsSrc, err)
			}
			effCtx.Net.AllowedPrivateHosts = append(effCtx.Net.AllowedPrivateHosts, norm)
		}
	}
	return nil
}

// SetupNetHandler configures Net effect security settings if the capability is granted.
func SetupNetHandler(effCtx *effects.EffContext, allowHTTP bool, allowDomains string, allowLocalhost bool, allowMetadata bool, timeout string) error {
	if effCtx.HasCap("Net") {
		// --net-timeout mirrors --process-timeout: the 30s default was a hard
		// ceiling with no flag, so a local 27B model answering in 45s looked
		// identical to a dead one (Daneel, 2026-09-11).
		if timeout != "" {
			d, err := time.ParseDuration(timeout)
			if err != nil || d <= 0 {
				return fmt.Errorf("invalid --net-timeout %q: want a positive Go duration such as 300s or 5m", timeout)
			}
			effCtx.Net.Timeout = d
		}
		effCtx.Net.AllowHTTP = allowHTTP
		effCtx.Net.AllowLocalhost = allowLocalhost
		effCtx.Net.AllowMetadata = allowMetadata
		if allowDomains != "" {
			for _, d := range strings.Split(allowDomains, ",") {
				d = strings.TrimSpace(d)
				if d != "" {
					effCtx.Net.AllowedDomains = append(effCtx.Net.AllowedDomains, d)
				}
			}
		}
	}
	return nil
}

// SetupStreamHandler initializes the Stream effect context if the capability is granted.
// Stream provides bidirectional WebSocket connections (M-STREAM-BIDI).
// --stream-max-message, --stream-idle-timeout, and --stream-max-duration without
// --caps Stream are errors, not ignored flags.
func SetupStreamHandler(effCtx *effects.EffContext, opts StreamOptions) error {
	if !effCtx.HasCap("Stream") {
		if opts.MaxMessage != "" {
			return fmt.Errorf("--stream-max-message needs --caps Stream")
		}
		if opts.IdleTimeout != "" {
			return fmt.Errorf("--stream-idle-timeout needs --caps Stream")
		}
		if opts.MaxDuration != "" {
			return fmt.Errorf("--stream-max-duration needs --caps Stream")
		}
		return nil
	}
	effCtx.Stream = effects.NewStreamContext()
	effCtx.Stream.AllowHTTP = opts.AllowHTTP
	effCtx.Stream.AllowLocalhost = opts.AllowLocalhost
	if opts.MaxMessage != "" {
		n, err := ParseStreamMaxMessage(opts.MaxMessage)
		if err != nil {
			return err
		}
		effCtx.Stream.MaxMessageSize = n
	}
	if opts.IdleTimeout != "" {
		d, err := ParseStreamDuration("--stream-idle-timeout", opts.IdleTimeout)
		if err != nil {
			return err
		}
		effCtx.Stream.IdleTimeout = d
	}
	if opts.MaxDuration != "" {
		d, err := ParseStreamDuration("--stream-max-duration", opts.MaxDuration)
		if err != nil {
			return err
		}
		effCtx.Stream.MaxDuration = d
	}
	for _, d := range strings.Split(opts.AllowDomains, ",") {
		if d = strings.TrimSpace(d); d != "" {
			effCtx.Stream.AllowedDomains = append(effCtx.Stream.AllowedDomains, d)
		}
	}
	return nil
}

// SetupProcessHandler initializes the Process effect context if the capability is granted.
// Process provides external command execution (M-PROCESS).
func SetupProcessHandler(effCtx *effects.EffContext, timeout string, allowlist string, maxOutput int64) error {
	return setupProcessHandler(effCtx, ProcessOptions{Timeout: timeout, Allowlist: allowlist, MaxOutput: maxOutput})
}

func setupProcessHandler(effCtx *effects.EffContext, opts ProcessOptions) error {
	if !effCtx.HasCap("Process") {
		return nil
	}

	pc := effects.NewProcessContext()
	pc.AllowEnv = opts.AllowEnv

	// Parse timeout duration
	if opts.Timeout != "" {
		d, err := time.ParseDuration(opts.Timeout)
		if err != nil {
			return fmt.Errorf("invalid --process-timeout %q: %w", opts.Timeout, err)
		}
		pc.Timeout = d
	}

	// Set max output
	if opts.MaxOutput > 0 {
		pc.MaxOutput = opts.MaxOutput
	}

	// Resolve allowlist (path-pinned at startup)
	if err := pc.ResolveAllowlist(opts.Allowlist); err != nil {
		return fmt.Errorf("invalid --process-allowlist: %w", err)
	}

	effCtx.Process = pc
	return nil
}

// SetupSharedIndexHandler initializes the SharedIndex effect context if the capability is granted.
// SharedIndex provides similarity-based semantic retrieval (M-DX16).
func SetupSharedIndexHandler(effCtx *effects.EffContext) {
	if effCtx.HasCap("SharedIndex") {
		// Initialize with in-memory index (default)
		// Future: could add flags for external index backends
		effCtx.SharedIndex = effects.NewSharedIndexContext(nil)
	}
}

// FlushDebugOutput collects Debug effect logs and prints them to stderr via
// the shared effects.DebugSink. minLevel is the --log-level threshold
// (0=DEBUG/TRACE, 1=INFO, 2=WARNING, 3=ERROR, 4=NONE). A non-empty label
// prefixes UNSTRUCTURED lines so batch output remains attributable even under
// --quiet; a structured (JSON-object) line is written verbatim so log
// consumers can parse it (M-DEBUG-SINK-STRUCTURED-LINES).
func FlushDebugOutput(effCtx *effects.EffContext, minLevel int, label string) {
	if effCtx == nil {
		return
	}
	effects.DebugSink{W: os.Stderr, MinLevel: minLevel, Label: label}.Flush(effCtx.Debug)
}

// ApplyPolicy binds an effect context to a resolved operator policy
// (M-EXECUTOR-POLICY-HARDENING M3). It runs AFTER the flag-driven handler
// setup and can only tighten what that produced:
//
//   - restricted mode refuses a configured proxy (Net.RefuseProxy) rather
//     than claiming destination-IP enforcement behind one;
//   - max_fs_transfer_bytes caps every FS read and write;
//   - the operator budgets (M4) become the shared ceiling.
//
// nil is a no-op: every non-policy run passes through unchanged.
func ApplyPolicy(effCtx *effects.EffContext, res *policy.Resolved) {
	if res == nil {
		return
	}
	if res.Restricted() {
		if effCtx.Net != nil {
			effCtx.Net.RefuseProxy = true
		}
		// HTTP Stream honors the proxy environment like Net, so restricted
		// mode refuses it the same way (m-net-effect-proxy-boundary M2).
		if effCtx.Stream != nil {
			effCtx.Stream.RefuseProxy = true
		}
		// M6: Process runs through the confined adapter (read-only git with
		// a hardened invocation), and `.git/` is read-only to the program so
		// the repo config the adapter trusts stays the launcher's.
		if effCtx.Process != nil {
			effCtx.Process.Confined = true
		}
		effCtx.Env.ProtectGitDir = true
	}
	if len(res.DenyWrite) > 0 {
		effCtx.Env.DenyWrite = append([]string{}, res.DenyWrite...)
	}
	if res.FSReadOnly {
		effCtx.Env.FSReadOnly = true
	}
	if res.MaxFSTransferBytes > 0 {
		if effCtx.Env.FSMaxBytes == 0 || res.MaxFSTransferBytes < effCtx.Env.FSMaxBytes {
			effCtx.Env.FSMaxBytes = res.MaxFSTransferBytes
		}
	}
	if len(res.Budgets) > 0 {
		effCtx.SetOperatorBudget(effects.NewOperatorBudget(res.Budgets))
	}
}
