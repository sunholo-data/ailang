package coordinator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// TaskExecutor orchestrates task execution across multiple providers.
// It routes tasks to the appropriate provider based on task type and
// provider capabilities.
type TaskExecutor struct {
	providers      []Provider
	defaultCoding  Provider // Default for coding tasks (bug-fix, feature, refactor, test)
	defaultSimple  Provider // Default for simple tasks (docs, research)
	scriptProvider Provider // Provider for deterministic script execution (v0.6.4+)
}

// NewTaskExecutor creates a new task executor with the given providers
func NewTaskExecutor(providers ...Provider) *TaskExecutor {
	te := &TaskExecutor{
		providers: providers,
	}

	// Set defaults based on provider type
	for _, p := range providers {
		if _, ok := p.(*ExecutorProvider); ok && te.defaultCoding == nil {
			// ExecutorProvider = CLI-based agentic coding (Claude, Gemini, Codex, etc.)
			te.defaultCoding = p
		}
		if _, ok := p.(*GeminiAPIProvider); ok && te.defaultSimple == nil {
			// API-based provider for simple text generation tasks
			te.defaultSimple = p
		}
	}

	return te
}

// DefaultTaskExecutor creates a TaskExecutor with all available providers.
// It discovers executor-based providers from the global executor factory,
// so adding a new executor (e.g., codex) only requires registering it via init().
func DefaultTaskExecutor() (*TaskExecutor, error) {
	var providers []Provider

	// Discover all registered executors from the factory
	for _, name := range executor.GlobalFactory().ListAvailable() {
		provider, err := NewExecutorProvider(name)
		if err != nil {
			continue // Skip executors that aren't available (e.g., binary not found)
		}
		providers = append(providers, provider)
	}

	// Try to create Gemini API provider (API-based, not executor-based)
	geminiAPI, err := NewGeminiAPIProvider()
	if err == nil {
		providers = append(providers, geminiAPI)
	}

	// Script provider is always available (no external dependencies)
	scriptProvider := NewScriptProvider()

	if len(providers) == 0 {
		// Even with no AI providers, scripts can still work
		te := NewTaskExecutor()
		te.scriptProvider = scriptProvider
		return te, nil
	}

	te := NewTaskExecutor(providers...)
	te.scriptProvider = scriptProvider
	return te, nil
}

// Execute runs a task using the best available provider
func (te *TaskExecutor) Execute(ctx context.Context, task *AnalyzedTask, opts *ExecuteOptions) (*ExecuteResult, error) {
	if opts == nil {
		opts = DefaultExecuteOptions()
	}

	// Check for script invoke type first (v0.6.4+)
	// Script execution is determined by InvokeConfig, not task type
	if opts.InvokeConfig != nil && opts.InvokeConfig.Type == "script" {
		if te.scriptProvider != nil {
			fmt.Printf("[DEBUG] TaskExecutor: Using script provider for task (invoke.type=script)\n")
			return te.scriptProvider.Execute(ctx, task, opts)
		}
		return &ExecuteResult{
			Success: false,
			Error:   "script provider not available",
		}, nil
	}

	// An agent that DECLARES a provider gets that provider or a loud failure.
	//
	// Found live 2026-08-26 (M-PIPELINE-RECONCILIATION e2e): selectProvider
	// returns the first registered provider whose CanHandle is true, and
	// ExecutorProvider.CanHandle is unconditionally true — so with
	// registration order varying per process, an eval-rig task declared
	// `provider: claude` executed under motoko-cli on one restart and would
	// have under opencode-cli on another. The agent's provider config was
	// decorative in the local path (the cloud path selects its job template
	// deterministically; only local execution had the roulette).
	if opts.AgentConfig != nil && opts.AgentConfig.Provider != "" {
		want := opts.AgentConfig.Provider
		var chosen Provider
		for _, p := range te.providers {
			name := p.Name()
			if name == want || strings.HasPrefix(name, want+"-") {
				chosen = p
				break
			}
		}
		if chosen == nil {
			names := make([]string, 0, len(te.providers))
			for _, p := range te.providers {
				names = append(names, p.Name())
			}
			return &ExecuteResult{
				Success: false,
				Error: fmt.Sprintf("agent %q declares provider %q, which is not registered (have: %s) — refusing to run on a different provider",
					opts.AgentConfig.ID, want, strings.Join(names, ", ")),
			}, nil
		}
		fmt.Printf("[DEBUG] TaskExecutor: Selected provider '%s' (declared by agent %q)\n", chosen.Name(), opts.AgentConfig.ID)
		return chosen.Execute(ctx, task, opts)
	}

	// Find the best AI provider for this task
	provider := te.selectProvider(task)
	if provider == nil {
		return &ExecuteResult{
			Success: false,
			Error:   "no provider available for this task type",
		}, nil
	}

	// Debug logging for provider selection
	hasEventHandler := opts.EventHandler != nil
	fmt.Printf("[DEBUG] TaskExecutor: Selected provider '%s' for task type '%s' (EventHandler: %v)\n",
		provider.Name(), task.Type, hasEventHandler)

	// Execute the task
	return provider.Execute(ctx, task, opts)
}

// ExecuteWithRetry runs a task with retry logic
func (te *TaskExecutor) ExecuteWithRetry(ctx context.Context, task *AnalyzedTask, opts *ExecuteOptions, maxRetries int) (*ExecuteResult, error) {
	if opts == nil {
		opts = DefaultExecuteOptions()
	}

	var lastResult *ExecuteResult
	baseDelay := opts.RetryBaseDelay

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff (injected, cancellable wait seam:
			// M-COORDINATOR-TEST-PARALLELISM). defaultWait returns ctx.Err()
			// as soon as the context is cancelled, so a cancelled context is
			// noticed immediately rather than after the full delay.
			delay := baseDelay * time.Duration(1<<(attempt-1))
			if err := opts.Wait(ctx, delay); err != nil {
				return nil, err
			}
		}

		result, err := te.Execute(ctx, task, opts)
		if err != nil {
			return nil, err
		}

		lastResult = result
		if result.Success {
			return result, nil
		}

		// Check if error is retryable
		if !isRetryable(result.Error) {
			return result, nil
		}
	}

	return lastResult, nil
}

// selectProvider chooses the best provider for a task
func (te *TaskExecutor) selectProvider(task *AnalyzedTask) Provider {
	// First, try to find a provider that explicitly handles this task type
	for _, p := range te.providers {
		if p.CanHandle(task) {
			return p
		}
	}

	// Fall back to defaults based on task type
	switch task.Type {
	case TaskTypeBugFix, TaskTypeFeature, TaskTypeRefactor, TaskTypeTest:
		if te.defaultCoding != nil {
			return te.defaultCoding
		}
	case TaskTypeDocs, TaskTypeResearch:
		if te.defaultSimple != nil {
			return te.defaultSimple
		}
	}

	// Last resort: return first available provider
	if len(te.providers) > 0 {
		return te.providers[0]
	}

	return nil
}

// ListProviders returns the names of all registered providers
func (te *TaskExecutor) ListProviders() []string {
	names := make([]string, len(te.providers))
	for i, p := range te.providers {
		names[i] = p.Name()
	}
	return names
}

// isRetryable checks if an executor result's error should trigger a retry.
// Our own execution timeouts are never retried — the agent was given its full
// configured timeout (v0.8.1); everything else is ai.ShouldRetry, the one
// classifier (M-V1-SIMPLIFY-S3 M4): rate limits, network and server errors
// retry, quota exhaustion and unrecognised errors do not.
func isRetryable(errMsg string) bool {
	if errMsg == "" || strings.HasPrefix(errMsg, "timeout after") {
		return false
	}
	return ai.ShouldRetry(errors.New(errMsg))
}
