package pi

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/pkg/executor"
	"github.com/sunholo-data/ailang/pkg/executor/nativesession"
)

// buildPiArgs assembles the pi CLI argument vector.
//
// Flags used:
//
//	--mode json        NDJSON event stream
//	-p                 non-interactive (process prompt and exit)
//	--model <prov/id>  model selection via provider-prefix shorthand
//	--no-session       ephemeral run (avoids ~/.pi/sessions/ pollution)
//	--no-tools | --no-builtin-tools --tools <mapped>   from AllowedTools (toolnames.go)
//	--thinking <lvl>   only when the registry declares reasoning_effort
//
// The directive is the trailing positional argument.
//
// NOT expressible here: the per-request output budget. pi has no max-tokens
// flag — it reads maxTokens from ~/.pi/agent/models.json and falls back to
// 16384 for any model that omits it (model-registry.js). task.MaxOutputTokens
// therefore CANNOT be forwarded from this side; the registry's declared budget
// reaches the wire only if the pi config carries the same number. Canonical
// copy: tools/pi-extensions/models.mission.json, drift-tested against
// models.yml by TestPiModelsConfigMatchesRegistry.
func buildPiArgs(model string, task *executor.Task, directive string) ([]string, error) {
	return buildPiArgsWithSession(model, task, directive, uuid.NewString())
}

func buildPiArgsWithSession(model string, task *executor.Task, directive, sessionID string) ([]string, error) {
	args := []string{
		"--mode", "json",
		"--model", model,
	}

	if config.CloudRunExecution() != "" {
		args = append(args, "--session-dir", nativesession.PiDir(task.ID), "--session-id", sessionID)
	} else {
		args = append(args, "--no-session")
	}

	args = append(args, "-p")

	// Empty = send no dial at all; provider default thinking. Validated here
	// rather than passed through, because pi rejects an unknown level with a
	// usage dump that reads like a harness bug.
	if task.ReasoningEffort != "" {
		if !validPiThinkingLevels[task.ReasoningEffort] {
			return nil, fmt.Errorf("pi: invalid reasoning_effort %q (want one of off, minimal, low, medium, high, xhigh, max)", task.ReasoningEffort)
		}
		args = append(args, "--thinking", task.ReasoningEffort)
	}

	// AGENTS.md / CLAUDE.md discovery is ON by default in pi. A frozen mission stage must
	// not inherit whatever those files happen to say today.
	if task.IsolateFromAmbientContext {
		args = append(args, "--no-context-files")
	}

	// The lean lane: a short fixed system prompt and no ambient discovery. The SAME
	// text is the system turn the fine-tune is trained on (tools/finetune), so it is
	// one constant, never assembled per run.
	if task.MinimalHarnessContext {
		args = append(args, "--system-prompt", LeanSystemPrompt)
		if !task.IsolateFromProjectExtensions {
			args = append(args, "--no-extensions")
		}
	}

	// No ambient discovery for the lean lane AND for every agent eval (#2154,
	// D-TRIAGE-79 = A): the skills catalog (~3.6k tokens measured 2026-11-06),
	// prompt templates and context files are whatever is installed on the machine,
	// so an eval result must not depend on them. pi's system prompt stays as it is
	// for an ordinary eval; extensions are evalExtensionArgs' job, below.
	// Pi eval baseline boundary: 2026-12-15.
	if task.MinimalHarnessContext || task.EvalRun {
		args = append(args, "--no-skills", "--no-prompt-templates")
		if !task.IsolateFromAmbientContext {
			args = append(args, "--no-context-files")
		}
	}

	// Both flags or neither — see isolationArgs.
	args = append(args, isolationArgs(task)...)

	// Canonical → pi names, erroring on an unmapped one (toolnames.go, D7).
	toolArgs, err := ToolArgs(task.AllowedTools)
	if err != nil {
		return nil, err
	}
	args = append(args, toolArgs...)

	guardArgs, err := evalShellGuardArgs(task)
	if err != nil {
		return nil, err
	}
	args = append(args, guardArgs...)

	containmentArgs, err := evalContainmentArgs(task)
	if err != nil {
		return nil, err
	}
	args = append(args, containmentArgs...)

	evalArgs, err := evalExtensionArgs(task, args)
	if err != nil {
		return nil, err
	}
	args = append(args, evalArgs...)

	for _, p := range config.PiExtraExt() {
		args = append(args, "-e", p)
	}

	args = append(args, directive)
	return args, nil
}

// effectiveToolPolicy is what a run's tool policy WAS, for banking: nil
// AllowedTools means pi's own defaults applied (sentinel); an explicit list —
// including an explicitly empty one — is banked verbatim.
func effectiveToolPolicy(task *executor.Task) []string {
	if task.AllowedTools == nil {
		return []string{executor.ToolPolicyCLIDefault}
	}
	out := make([]string, len(task.AllowedTools))
	copy(out, task.AllowedTools)
	return out
}

// validPiThinkingLevels is pi's --thinking vocabulary (cli/args.js
// VALID_THINKING_LEVELS). Wider than the registry's off/low/medium/high, so a
// models.yml value is always accepted; the extra two are pi-only.
var validPiThinkingLevels = map[string]bool{
	"off": true, "minimal": true, "low": true,
	"medium": true, "high": true, "xhigh": true, "max": true,
}
