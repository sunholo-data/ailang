package config

import (
	"fmt"
	"strconv"
	"strings"
)

// Compiler and runtime knobs (M-V1-SIMPLIFY-S4 M2). The DEBUG_* switches
// stay where they are by rule; these are the operator-facing ones.
const (
	EnvIFCCorpus            = "AILANG_IFC_CORPUS"
	EnvNoPrelude            = "AILANG_NO_PRELUDE"
	EnvRecordsV2            = "AILANG_RECORDS_V2"
	EnvDTree                = "AILANG_DTREE"
	EnvNoCache              = "AILANG_NO_CACHE"
	EnvRelaxModules         = "AILANG_RELAX_MODULES"
	EnvSeed                 = "AILANG_SEED"
	EnvTZ                   = "TZ"
	EnvLang                 = "LANG"
	EnvFSSandbox            = "AILANG_FS_SANDBOX"
	EnvFSSandboxDebug       = "AILANG_FS_SANDBOX_DEBUG"
	EnvFSMaxBytes           = "AILANG_FS_MAX_BYTES"
	EnvNetMaxBytes          = "AILANG_NET_MAX_BYTES"
	EnvNetAllowPrivateCIDRs = "AILANG_NET_ALLOW_PRIVATE_CIDRS"
	EnvNetAllowPrivateHosts = "AILANG_NET_ALLOW_PRIVATE_HOSTS"
	EnvRedactEnv            = "AILANG_REDACT_ENV"
	EnvEngineReport         = "AILANG_ENGINE_REPORT"
	EnvCompile              = "AILANG_COMPILE"
	EnvCompileTrace         = "AILANG_COMPILE_TRACE"
	EnvDevStdlib            = "AILANG_DEV_STDLIB"
	EnvMetrics              = "AILANG_METRICS"
	EnvMetricsDebug         = "AILANG_METRICS_DEBUG"
	EnvMetricsVerbose       = "AILANG_METRICS_VERBOSE"
	EnvHubURL               = "AILANG_HUB_URL"
	EnvDumpSMT              = "AILANG_DUMP_SMT"
	EnvVerifyCache          = "AILANG_VERIFY_CACHE"
	EnvNoVersionWarnings    = "AILANG_NO_VERSION_WARNINGS"
	EnvQuietWarnings        = "AILANG_QUIET_WARNINGS"
	EnvGOGC                 = "GOGC"
	EnvMemLimit             = "AILANG_MEMLIMIT"
	EnvGOMEMLIMIT           = "GOMEMLIMIT"
	EnvNoColor              = "NO_COLOR"
	EnvTerm                 = "TERM"
)

var compilerVars = []Var{
	{EnvIFCCorpus, "", AreaCompiler, "Path-list of source roots for the opt-in IFC function-value corpus diagnostic test; unset skips that test."},
	{EnvNoPrelude, "0", AreaCompiler, "1 starts the type checker with an empty instance environment instead of auto-importing std/prelude's Eq, Ord, Num and Show instances."},
	{EnvRecordsV2, "0", AreaCompiler, "1 enables the records-v2 type-checker path."},
	{EnvDTree, "0", AreaCompiler, "1 compiles match expressions through the experimental decision-tree compiler (no guards, no list/record/tuple patterns)."},
	{EnvNoCache, "0", AreaCompiler, "1 disables the compile cache for this run."},
	{EnvRelaxModules, "", AreaCompiler, "1, true or yes relaxes module checking, the same as --relax-modules; the flag and the variable are OR-ed."},
	{EnvSeed, "", AreaCompiler, "Integer seed for the effect runtime; when present, seeded mode may draw from Rand."},
	{EnvTZ, "UTC", AreaCompiler, "Time zone the Clock effect reports."},
	{EnvLang, "C", AreaCompiler, "Locale the effect runtime reports."},
	{EnvFSSandbox, "", AreaCompiler, "Directory the FS effect is confined to; empty means no sandbox."},
	{EnvFSSandboxDebug, "0", AreaCompiler, "1 logs every sandbox rejection to stderr."},
	{EnvFSMaxBytes, "", AreaCompiler, "Cap on every FS read (a byte count or K/M/G/T-suffixed size); unset or 0 is unbounded, --fs-max-bytes overrides it, and a malformed value is an error. serve-api uses its upload cap instead."},
	{EnvNetMaxBytes, "", AreaCompiler, "Cap on each Net (std/net, std/web) HTTP response body, for run and serve-api (a positive byte count or K/M/G/T-suffixed size); unset keeps the 5 MB default, --net-max-bytes overrides it, and zero or a malformed value is an error. Over the cap fails with BodyTooLarge(<cap>) (httpRequest*) or E_NET_BODY_TOO_LARGE (httpGet/httpPost). The body is buffered whole in memory, so budget at least twice the cap per in-flight response."},
	{EnvNetAllowPrivateCIDRs, "", AreaCompiler, "Comma-separated private CIDRs or bare IPs (e.g. 10.20.0.0/16,fd12:3456::/32) permitted for Net requests including Net[scope=public]; --net-allow-private-cidrs overrides it. Never admits cloud metadata (169.254.169.254, fd00:ec2::254), loopback, or link-local."},
	{EnvNetAllowPrivateHosts, "", AreaCompiler, "Comma-separated hostnames or *.suffix wildcards (e.g. *.privatelink.blob.core.windows.net) permitted to resolve to private IPs for Net requests including Net[scope=public]; --net-allow-private-hosts overrides it. Never admits cloud metadata, loopback, or link-local."},
	{EnvCompile, "on", AreaCompiler, "Compile functions over numbers to machine code: off, on (the functions in which a program spends its time), or always (before the first call; for tests). Results are the same. Where the system cannot run compiled code, the default uses the bytecode VM, and on or always is an error."},
	{EnvCompileTrace, "0", AreaCompiler, "1 logs per-function kernel compilation decisions (compiled vs refused: <reason>) to stderr, and when compiling stops because the budget is used."},
	{EnvDevStdlib, "0", AreaCompiler, "1 allows unreleased stdlib symbols present in the installed binary's embedded std/ during stdlib-floor checks (PUB027 info badge instead of gate)."},
	{EnvEngineReport, "", AreaCompiler, "File `ailang run` writes the engine of the entry function to: vm or evaluator. Set by the eval harness, which banks it on each row; empty writes nothing."},
	{EnvRedactEnv, "on", AreaCompiler, "off disables redaction of sensitive environment values in traces and errors."},
	{EnvMetrics, "0", AreaCompiler, "1 collects pipeline phase timings and memory for each compile."},
	{EnvMetricsDebug, "0", AreaCompiler, "1 prints the raw phase-timing map to stderr."},
	{EnvMetricsVerbose, "0", AreaCompiler, "1 prints a metrics summary to stderr at the end of the run."},
	{EnvHubURL, "", AreaCompiler, "Collaboration-hub URL the metrics collector POSTs to; unset sends nothing."},
	{EnvDumpSMT, "", AreaCompiler, "Set to anything to keep the SMT-LIB file handed to Z3 instead of deleting it (on cache misses; set AILANG_VERIFY_CACHE=off to force Z3)."},
	{EnvVerifyCache, "on", AreaCompiler, "off disables the per-function Z3 verification result cache under AILANG_STATE_DIR/verify-cache."},
	{EnvNoVersionWarnings, "", AreaCompiler, "Set to anything to suppress the stdlib version-mismatch warning."},
	{EnvQuietWarnings, "", AreaCompiler, "Set by the CLI in JSON and quiet modes to suppress the stdlib version warning and the notice that --evaluator is deprecated."},
	{EnvGOGC, "", AreaCompiler, "Go's GC percent; when unset the run and exec commands raise it to 500 for a faster compile."},
	{EnvGOMEMLIMIT, "", AreaCompiler, "Go's own soft memory limit, applied by the Go runtime itself; ailang only reports it (doctor memory). Prefer AILANG_MEMLIMIT, which also understands cgroup."},
	{EnvNoColor, "", AreaCompiler, "Any non-empty value disables ANSI colour in CLI output (https://no-color.org). Colour is also off whenever stdout is not a terminal."},
	{EnvTerm, "", AreaCompiler, "The terminal type as the shell set it; dumb disables ANSI colour in CLI output."},
	{EnvMemLimit, "", AreaCompiler, "Go soft memory limit for run and serve-api: a size (256MB, 1GB) or the literal cgroup (the container's cgroup limit x 0.9); unset applies none, --max-memory overrides it, and a malformed value is an error. Best-effort GC tuning, not a hard bound."},
}

// NoPrelude reports AILANG_NO_PRELUDE=1.
func NoPrelude() bool { return getOr(EnvNoPrelude) == "1" }

// RecordsV2 reports AILANG_RECORDS_V2=1.
func RecordsV2() bool { return getOr(EnvRecordsV2) == "1" }

// DTree reports AILANG_DTREE=1.
func DTree() bool { return getOr(EnvDTree) == "1" }

// NoCache reports AILANG_NO_CACHE=1.
func NoCache() bool { return getOr(EnvNoCache) == "1" }

// RelaxModules reports whether AILANG_RELAX_MODULES is 1, true or yes
// (case-insensitive). Callers OR it with their --relax-modules flag.
func RelaxModules() bool {
	switch strings.ToLower(get(EnvRelaxModules)) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// Seed returns AILANG_SEED parsed as int64 and whether it was set to a valid
// integer. An unparseable value counts as unset, as it always did.
func Seed() (int64, bool) {
	s := get(EnvSeed)
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// TZ returns TZ, default UTC.
func TZ() string { return getOr(EnvTZ) }

// Locale returns LANG, default C.
func Locale() string { return getOr(EnvLang) }

// FSSandbox returns AILANG_FS_SANDBOX, "" when no sandbox is set.
func FSSandbox() string { return get(EnvFSSandbox) }

// Compile returns AILANG_COMPILE: "off", "on" or "always". Another value is an
// error. asked is false if the variable is not set and mode is the default.
func Compile() (mode string, asked bool, err error) {
	switch v := getOr(EnvCompile); v {
	case "off", "on", "always":
		return v, get(EnvCompile) != "", nil
	default:
		return "", true, fmt.Errorf("%s=%q: want off, on or always", EnvCompile, v)
	}
}

// CompileTrace reports whether AILANG_COMPILE_TRACE=1 enables kernel
// compilation tracing on stderr.
func CompileTrace() bool { return getOr(EnvCompileTrace) == "1" }

// DevStdlib reports whether AILANG_DEV_STDLIB=1 enables the embedded std/
// overlay for unreleased stdlib symbols during stdlib-floor checks.
func DevStdlib() bool { return getOr(EnvDevStdlib) == "1" }

// EngineReport returns AILANG_ENGINE_REPORT, "" when nobody asked for a report.
func EngineReport() string { return get(EnvEngineReport) }

// FSMaxBytes returns the AILANG_FS_MAX_BYTES cap in bytes and whether it was
// set; a malformed value is an error (a safety cap never falls back).
func FSMaxBytes() (int64, bool, error) {
	raw := strings.TrimSpace(get(EnvFSMaxBytes))
	if raw == "" {
		return 0, false, nil
	}
	n, err := ParseByteSize(raw)
	if err != nil {
		return 0, true, fmt.Errorf("%s: %w", EnvFSMaxBytes, err)
	}
	return n, true, nil
}

// NetMaxBytes returns the AILANG_NET_MAX_BYTES cap in bytes and whether it
// was set. Zero, negative or malformed is an error: a cap of 0 would refuse
// every response, and a safety cap never falls back to a default.
func NetMaxBytes() (int64, bool, error) {
	raw := strings.TrimSpace(get(EnvNetMaxBytes))
	if raw == "" {
		return 0, false, nil
	}
	n, err := ParseByteSize(raw)
	if err != nil {
		return 0, true, fmt.Errorf("%s: %w", EnvNetMaxBytes, err)
	}
	if n < 1 {
		return 0, true, fmt.Errorf("%s must be a positive size, got %q", EnvNetMaxBytes, raw)
	}
	return n, true, nil
}

// NetAllowPrivateCIDRs returns the raw AILANG_NET_ALLOW_PRIVATE_CIDRS value.
func NetAllowPrivateCIDRs() string { return strings.TrimSpace(get(EnvNetAllowPrivateCIDRs)) }

// NetAllowPrivateHosts returns the raw AILANG_NET_ALLOW_PRIVATE_HOSTS value.
func NetAllowPrivateHosts() string { return strings.TrimSpace(get(EnvNetAllowPrivateHosts)) }

// FSSandboxDebug reports AILANG_FS_SANDBOX_DEBUG=1.
func FSSandboxDebug() bool { return getOr(EnvFSSandboxDebug) == "1" }

// RedactEnv reports whether env-value redaction is on: anything but
// AILANG_REDACT_ENV=off.
func RedactEnv() bool { return getOr(EnvRedactEnv) != "off" }

// Metrics reports AILANG_METRICS=1.
func Metrics() bool { return getOr(EnvMetrics) == "1" }

// MetricsDebug reports AILANG_METRICS_DEBUG=1.
func MetricsDebug() bool { return getOr(EnvMetricsDebug) == "1" }

// MetricsVerbose reports AILANG_METRICS_VERBOSE=1.
func MetricsVerbose() bool { return getOr(EnvMetricsVerbose) == "1" }

// HubURL returns AILANG_HUB_URL, "" when unset.
func HubURL() string { return get(EnvHubURL) }

// DumpSMT reports whether AILANG_DUMP_SMT is set.
func DumpSMT() bool { return get(EnvDumpSMT) != "" }

// VerifyCacheEnabled reports whether the Z3 verification result cache is on
// (everything except AILANG_VERIFY_CACHE=off, 0, or false; default on).
func VerifyCacheEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(getOr(EnvVerifyCache))) {
	case "off", "0", "false":
		return false
	default:
		return true
	}
}

// NoColor reports whether NO_COLOR is set to a non-empty value
// (https://no-color.org: any non-empty value disables colour).
func NoColor() bool { return get(EnvNoColor) != "" }

// Term returns $TERM verbatim, "" when unset.
func Term() string { return get(EnvTerm) }

// StdlibVersionWarningsSuppressed reports whether either
// AILANG_NO_VERSION_WARNINGS or AILANG_QUIET_WARNINGS is set.
func StdlibVersionWarningsSuppressed() bool {
	return get(EnvNoVersionWarnings) != "" || get(EnvQuietWarnings) != ""
}

// MemLimit returns the raw AILANG_MEMLIMIT text; cmd/ailang resolves it.
func MemLimit() string { return get(EnvMemLimit) }

// GOMEMLIMIT returns Go's own GOMEMLIMIT text, "" when unset.
func GOMEMLIMIT() string { return get(EnvGOMEMLIMIT) }

// GOGC returns the raw GOGC text, "" when unset.
func GOGC() string { return get(EnvGOGC) }

// GOGCSet reports whether the operator set GOGC, in which case the CLI
// leaves the GC percent alone.
func GOGCSet() bool { return get(EnvGOGC) != "" }

// IFCCorpus returns the source-root path list for opt-in IFC corpus verification.
func IFCCorpus() string { return get(EnvIFCCorpus) }

// QuietWarnings reports whether AILANG_QUIET_WARNINGS is set.
func QuietWarnings() bool { return get(EnvQuietWarnings) != "" }
