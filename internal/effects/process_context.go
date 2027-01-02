package effects

import (
	"time"
)

// ProcessContext provides configuration for Process effect security
//
// The process context holds security settings for command execution:
//   - Timeout enforcement (default: 30s)
//   - Output size limits (default: 10MB)
//   - Command allowlist with path-pinned resolution
//   - Working directory from sandbox
//   - Managed process tracking (M-ASYNC-IO Phase 3)
type ProcessContext struct {
	AllowEnv     []string          // Names to inherit from the host. Nil inherits all, empty inherits none.
	Timeout      time.Duration     // Maximum execution time
	MaxOutput    int64             // Maximum stdout/stderr bytes before kill
	Allowlist    map[string]string // Allowed commands: name → resolved absolute path (nil = all)
	HasAllowlist bool              // True if allowlist was explicitly set
	// Subcommands narrows an allowlisted command to arg-prefix chains, keyed the
	// same way as Allowlist (the entry as written: name or absolute path). An
	// entry `git:status,gh:pr:list` yields {"git": [["status"]], "gh": [["pr","list"]]}.
	// A command absent from this map may run with any arguments (M-PROCESS-SUBCMD).
	Subcommands map[string][][]string
	// Confined (restricted policy mode, M-EXECUTOR-POLICY-HARDENING M6): only
	// entries with a confined schema run, through the hardened invocation
	// process_confined.go builds; exec only — spawn/async are refused.
	Confined bool

	// Managed process fields are platform-specific (see process_context_managed.go)
	managedState
}

// NewProcessContext creates a new process context with secure defaults
func NewProcessContext() *ProcessContext {
	return &ProcessContext{
		Timeout:   30 * time.Second,
		MaxOutput: 10 * 1024 * 1024, // 10 MB
	}
}
