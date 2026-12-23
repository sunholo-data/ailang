package eval_harness

import (
	"sort"
	"testing"
)

// validThinkingStates is the closed vocabulary for ModelConfig.DefaultThinking.
var validThinkingStates = map[string]bool{
	"on": true, "off": true, "always_on": true, "none": true, "unknown": true,
}

// TestModels_DefaultThinkingIsExplicit (M-EVAL-TOKEN-HEADROOM P2) requires every
// entry to declare its default thinking state.
//
// Why this is a hard gate rather than a nice-to-have: the harness sends no
// `thinking` control, so each model runs at its VENDOR default — and those
// disagree (Opus 5 / Sonnet 5 think, Opus 4.8 does not, Fable 5 cannot be
// stopped, gemini-3-5-flash-lite has no thinking at all). Without this column a
// reader cannot tell whether a row's output-token count reflects the answer or
// the reasoning, which is exactly how GLM-5.2's truncation was misread as a
// capability regression in June 2026.
//
// "unknown" is a permitted value ON PURPOSE. A guess is worse than an admission
// here: a wrong label silently corrupts an efficiency comparison, whereas
// "unknown" correctly withholds the row from one.
func TestModels_DefaultThinkingIsExplicit(t *testing.T) {
	c, err := LoadModelsConfig("../../../internal/modelreg/models.yml")
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	var missing, invalid []string
	for name, m := range c.Models {
		switch {
		case m.DefaultThinking == "":
			missing = append(missing, name)
		case !validThinkingStates[m.DefaultThinking]:
			invalid = append(invalid, name+"="+m.DefaultThinking)
		}
	}
	sort.Strings(missing)
	sort.Strings(invalid)

	if len(missing) > 0 {
		t.Errorf("%d entries have no default_thinking (add one of on/off/always_on/none/unknown): %v",
			len(missing), missing)
	}
	if len(invalid) > 0 {
		t.Errorf("%d entries have an out-of-vocabulary default_thinking: %v", len(invalid), invalid)
	}
}

// TestModels_CloudHeadroomEqualised (M-EVAL-TOKEN-HEADROOM P3) pins the headroom
// policy: every CLOUD entry sits at the 65536 target, or at a lower declared
// ceiling that is annotated as such.
//
// Unequal headroom is a silent, DIRECTIONAL confound — a thinking model on a
// small budget looks like a weak model. Equalising is also what converts running
// out of tokens from a harness artifact into real efficiency signal.
//
// Local (ollama) rows are exempt: their ceiling is VRAM-bound, not a policy choice.
func TestModels_CloudHeadroomEqualised(t *testing.T) {
	const target = 65536

	// Entries permitted below target, with the reason. Anything not listed here
	// must sit exactly at the target.
	ceilingLimited := map[string]int{
		// Anthropic family cap for the non-streaming Messages API as encoded in
		// this repo. 2.3% under target; not worth a hard 400 to close.
		"claude-opus-5-6": 64000, "claude-sonnet-5-6": 64000,
		"claude-opus-5-5": 64000,
		"claude-opus-5":   64000, "claude-opus-4-8": 64000, "claude-opus-4-7": 64000,
		"claude-opus-4-6": 64000, "claude-opus-4-5": 64000, "claude-fable-5": 64000,
		"claude-fable-5-1":  64000,
		"claude-fable-5-2":  64000,
		"claude-sonnet-5-5": 64000,
		"claude-sonnet-5":   64000, "claude-sonnet-4-6": 64000, "claude-sonnet-4-5": 64000,
		"claude-haiku-5-5": 64000,
		"claude-haiku-4-5": 64000, "opencode-sonnet-4-6": 64000, "opencode-haiku": 64000,
		"pi-claude-sonnet-4-6": 64000, "pi-claude-haiku-4-5": 64000,
		// Hard provider ceilings verified via the OpenRouter endpoints API
		// (2026-07-27): max_completion_tokens across ALL upstreams.
		"or-deepseek-v3": 16384, "or-qwen-2-5-72b": 16384,
		// Tencent Hy4 preview (2026-09-01): /endpoints reports ONE upstream
		// (Tencent first-party) at max_completion_tokens 64000, so 65536 is
		// unreachable — and with a single route there is no provider order to
		// pin that would raise it.
		"or-hy4-preview": 64000,
		// Gemini 4 Argon (2026-10-13): Vertex docs cap a single request at
		// 65,536 thinking+output tokens, "or 32,768 for non-streaming direct
		// HTTP requests" — and standard eval uses non-streaming generateContent.
		// Vertex clamps silently (1,000,000 returns 200), so the API cannot
		// confirm this; it is docs-sourced, see the models.yml row.
		"gemini-4-argon": 32768,
		// Gemini 4 Carbon (API-callable 2026-11-10): same Vertex non-streaming
		// ceiling as Argon; 65537 also returned 200 STOP (silent clamp).
		"gemini-4-carbon": 32768,
		// TypeSafe Jev is a text->decisions model (M-AI-DECIDE-SYSTEM-ONE M2):
		// it never generates a completion, so output headroom is meaningless.
		// 28800 is the value /endpoints reports (2026-09-17 endpoint); the row
		// exists only so the observatory can price Broadcast spans, and it is
		// in no suite list (TestModels_TypeSafeJevIsPricedButNotInAnySuite).
		"or-typesafe-jev-1-13": 28800,

		// HARNESS ceiling, not a provider one — and the only one here proven by
		// reading the actual request rather than a vendor doc. pi-ai's
		// buildBaseOptions (dist/providers/simple-options.js:4) computes
		// Math.min(model.maxTokens, 32000) whenever the caller passes no explicit
		// maxTokens, and pi-coding-agent never does for main agent turns. So every
		// openai-compat pi lane is capped at 32000 regardless of what any config
		// says, and pi exposes neither a max-tokens flag nor a request hook to
		// raise it.
		//
		// Measured on the wire 2026-08-26 via OpenRouter Broadcast: declaring
		// 20000 sent max_completion_tokens=20000, declaring 65536 sent 32000 —
		// i.e. exactly min(declared, 32000). These rows now declare the truth;
		// restoring 65536 would only reinstate a fiction CI was pinning.
		// Re-verify with scripts/check_pi_wire_budget.sh.
		"pi-gpt5-4": 32000, "pi-gemini-3-flash-preview": 32000,
		"pi-or-deepseek-v4-flash": 32000,
		// Same pi harness clamp; bare-id A/B control for the evaluator route (2026-09-08).
		"pi-or-deepseek-v4-flash-bare": 32000,
		// Same pi harness clamp, for the binary mission path's evaluator lane, which has
		// led with pi since 2026-09-14. INHERITED rather than separately measured: the
		// clamp is in pi-ai's buildBaseOptions for every openai-compat provider, and
		// minimax-m3 reaches OpenRouter over the same openai-compat lane as the deepseek
		// rows above, so the mechanism is identical rather than model-specific. Confirm
		// with scripts/check_pi_wire_budget.sh if this row ever needs to carry weight on
		// its own. The opencode sibling declares 65536 because opencode has no such clamp.
		//
		// Resolved from a duplicate: V1 iteration 354 fixed this red forward (#1165) while
		// an attended session fixed it independently (242075de9). Both added the same
		// entry; this keeps one, with the mechanism note from the attended side and the
		// routing context from the loop's.
		"pi-or-minimax-m3": 32000,
		// Same pi harness clamp again, for the binary mission path's DESIGNER and PLANNER
		// lanes, which lead with pi from 2026-09-21. Same inheritance argument as the row
		// above: kimi-k3 reaches OpenRouter over the same openai-compat lane, so the clamp
		// is the harness's, not the model's. The opencode sibling (opencode-or-kimi-k3)
		// declares 65536 because opencode has no such clamp — the two rows differing is
		// the mechanism showing through, not a transcription error.
		"pi-or-kimi-k3": 32000,
		// Same pi harness clamp, for the executor fallback's metered rung from 2026-09-25
		// (deepseek-v4.1-flash replaced 0731). Same openai-compat lane as pi-or-deepseek-v4-flash.
		"pi-or-deepseek-v4-1-flash": 32000,
		// D-FLEET-35 A (Mark, attended 2026-11-16): the driver's designer rung
		// pi:openrouter/z-ai/glm-5.3, at the 32000 the rig's installed pi config has carried
		// since 10-07. Wire check 2026-11-16 on pi 0.85.1 (scripts/check_pi_wire_budget.sh):
		// kimi-k3 and minimax-m3 sent max_completion_tokens 32000 with maxTokens 32000
		// installed. That shows the installed cap is honoured; it does not prove the clamp.
		"pi-or-glm-5-3": 32000,

		// ONE WIRE CONFIG PER MODEL (Mark, 2026-10-16: option A). Every
		// z-ai/glm-5.3-flash row, whatever the harness, declares the hosts' 131072
		// ceiling with reasoning_effort "high". Before this the motoko rows were held
		// at 32000 "to match pi's wire budget" — but OpenRouter Broadcast showed pi
		// sending max_completion_tokens ~943k (pi 0.85.1 does NOT apply the
		// min(maxTokens, 32000) clamp described above for these rows: its installed
		// models.json lacked the model, so it used its catalogue's 943717 uncapped).
		// The 32k "parity" was itself the confound: motoko hit it 27x on the hard
		// set (finish=length) and pi never did. The clamp claim for the other pi
		// rows above is therefore unverified on 0.85.1 — re-run
		// scripts/check_pi_wire_budget.sh before relying on it.
		"motoko-or-glm-5-3-flash": 131072, "motoko-lane-or-glm-5-3-flash": 131072,
		"pi-or-glm-5-3-flash": 131072, "opencode-or-glm-5-3-flash": 131072, "or-glm-5-3-flash": 131072,
	}

	c, err := LoadModelsConfig("../../../internal/modelreg/models.yml")
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	var offTarget []string
	for name, m := range c.Models {
		if m.Provider == "ollama" || m.Provider == "ollama-rig" {
			continue // VRAM-bound, out of scope
		}
		want := target
		if v, ok := ceilingLimited[name]; ok {
			want = v
		}
		if m.MaxOutputTokens != want {
			offTarget = append(offTarget, name)
		}
	}
	sort.Strings(offTarget)

	if len(offTarget) > 0 {
		t.Errorf("%d cloud entries are off-policy (want %d, or a documented ceiling): %v\n"+
			"If a model genuinely cannot reach %d, add it to ceilingLimited WITH the verified "+
			"provider ceiling — do not silently lower the row.",
			len(offTarget), target, offTarget, target)
	}
}
