package config

// Locations: where AILANG keeps state and where it finds its inputs.
const (
	EnvStateDir          = "AILANG_STATE_DIR"
	EnvCacheDir          = "AILANG_CACHE_DIR"
	EnvStdlibPath        = "AILANG_STDLIB_PATH"
	EnvGOPATH            = "GOPATH"
	EnvProjectRoot       = "AILANG_PROJECT_ROOT"
	EnvExamples          = "AILANG_EXAMPLES"
	EnvPackageRoot       = "AILANG_PACKAGE_ROOT"
	EnvAilangHome        = "AILANG_HOME"
	EnvZ3Path            = "AILANG_Z3_PATH"
	EnvBrowserProfileDir = "AILANG_BROWSER_PROFILE_DIR"
	EnvHome              = "HOME"
	EnvXDGCacheHome      = "XDG_CACHE_HOME"
	EnvXDGDataHome       = "XDG_DATA_HOME"
	EnvAppData           = "APPDATA"
	EnvCheckpointRoot    = "AILANG_CHECKPOINT_ROOT"
	EnvDelegatedFrom     = "AILANG_DELEGATED_FROM"
)

var pathVars = []Var{
	{EnvPackageRoot, "", AreaPaths, "Read-only, operator-provisioned package root (<vendor>/<name>/<version>) for registry AND git packages. When set, resolution uses only this root, with no HOME cache fallback; never written or created. Set by the host, never the agent."},
	{EnvAilangHome, "~/.ailang", AreaPaths, "Base directory for the package user directory (registry cache at <dir>/cache/registry, git cache at <dir>/cache/git, shims at <dir>/bin). Unset or empty falls back to ~/.ailang. Separate from AILANG_PACKAGE_ROOT, which is read-only and skips caching."},
	{EnvStateDir, "~/.ailang", AreaPaths, "Directory for every local store (SQLite databases, ledgers, locks). Read by internal/statedir itself — a stdlib-only leaf that cannot import this package — and registered here so the reference lists it."},
	{EnvCacheDir, "", AreaPaths, "Absolute root of the compile cache (<dir>/compile) and the prompt cache; unset means $XDG_CACHE_HOME/ailang, else ~/.cache/ailang. A project's own .ailang/cache is never read. The compile directory must belong to you or root and be writable by nobody else, or it is not used. Restricted `run --policy` honours non-empty overrides, and the program cannot write them; empty/unset uses a private per-run temp directory outside `fs_sandbox`, removed after the worker exits (cold compilation). An inside-sandbox `TMPDIR` is refused. `trusted_host` keeps normal defaults."},
	{EnvStdlibPath, "", AreaPaths, "Path-list (OS separator) of stdlib directories; the first holding io.ail is the stdlib root for the whole process. Beats ./std and the installed copies; loses only to --stdlib-path. Set but holding no stdlib is an error. Unset falls through to ./std, <binary>/../std, the user data dir, system dirs, then the stdlib built into the binary."},
	{EnvGOPATH, "", AreaPaths, "Go workspace; the eval harness looks for $GOPATH/bin/ailang after PATH and ./bin."},
	{EnvProjectRoot, "", AreaPaths, "Root the embed engine resolves module paths against; must contain the requested module or Load fails."},
	{EnvExamples, "", AreaPaths, "Directory `ailang examples` reads instead of searching upward from the binary. Unset tries next to the binary, ~/.ailang/examples, the working directory (not when AILANG_AGENT_POLICY is set), then the corpus built into the binary."},
	{EnvZ3Path, "", AreaPaths, "Path of the z3 binary, tried before PATH and the usual install locations."},
	{EnvBrowserProfileDir, "", AreaPaths, "Root for browser profiles used by the browser commands; unset derives one under the state dir."},
	{EnvHome, "", AreaPaths, "The user's home directory as the shell set it; used where a plist or a data-dir convention needs the literal value rather than os.UserHomeDir."},
	{EnvXDGCacheHome, "", AreaPaths, "XDG cache base; the compile and prompt caches live at $XDG_CACHE_HOME/ailang when AILANG_CACHE_DIR is unset. A relative value is ignored."},
	{EnvXDGDataHome, "", AreaPaths, "XDG data base on Linux/BSD; the installed stdlib lives under it (else ~/.local/share)."},
	{EnvAppData, "", AreaPaths, "Windows application-data base; the installed stdlib lives under it."},
	{EnvCheckpointRoot, "", AreaPaths, "Root of the package checkpoint store (<root>/<checkout-id>/<vendor>/<name>/); unset means <state dir>/checkpoints. Must lie outside every package directory, or a checkpoint would change the hash it is keyed by."},
	{EnvDelegatedFrom, "", AreaPaths, "1-hop loop guard set by ailang or ailang-ops before exec-delegating a command to its companion binary; refuses a second hop with exit code 2."},
}

// DelegatedFrom returns AILANG_DELEGATED_FROM, "" when unset.
func DelegatedFrom() string { return get(EnvDelegatedFrom) }

// CheckpointRoot returns AILANG_CHECKPOINT_ROOT, "" when unset.
func CheckpointRoot() string { return get(EnvCheckpointRoot) }

// CacheDir returns AILANG_CACHE_DIR, "" when unset.
func CacheDir() string { return get(EnvCacheDir) }

// StdlibPath returns AILANG_STDLIB_PATH verbatim (a path-list), "" when unset.
func StdlibPath() string { return get(EnvStdlibPath) }

// GOPATH returns GOPATH verbatim, "" when unset.
func GOPATH() string { return get(EnvGOPATH) }

// ProjectRoot returns AILANG_PROJECT_ROOT, "" when unset.
func ProjectRoot() string { return get(EnvProjectRoot) }

// ExamplesDir returns AILANG_EXAMPLES, "" when unset.
func ExamplesDir() string { return get(EnvExamples) }

// Z3Path returns AILANG_Z3_PATH, "" when unset.
func Z3Path() string { return get(EnvZ3Path) }

// BrowserProfileDir returns AILANG_BROWSER_PROFILE_DIR, "" when unset.
func BrowserProfileDir() string { return get(EnvBrowserProfileDir) }

// Home returns $HOME verbatim, "" when unset. Prefer os.UserHomeDir unless
// the literal variable is what is wanted (rendering a plist, a data-dir
// convention that reads $HOME by contract).
func Home() string { return get(EnvHome) }

// XDGCacheHome returns XDG_CACHE_HOME, "" when unset.
func XDGCacheHome() string { return get(EnvXDGCacheHome) }

// XDGDataHome returns XDG_DATA_HOME, "" when unset.
func XDGDataHome() string { return get(EnvXDGDataHome) }

// AppData returns APPDATA, "" when unset.
func AppData() string { return get(EnvAppData) }

// PackageRoot returns the exclusive operator-provisioned registry and git package root, or empty.
func PackageRoot() string { return get(EnvPackageRoot) }

// AilangHome returns AILANG_HOME verbatim, "" when unset.
func AilangHome() string { return get(EnvAilangHome) }
