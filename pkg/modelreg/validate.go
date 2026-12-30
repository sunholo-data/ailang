package modelreg

import (
	"fmt"
	"sort"
	"strings"
)

// M-MODEL-REGISTRY-SINGLE-SOURCE M4 (decision D1(a)).
//
// D1(a) was ratified with one cost accepted explicitly: PRICING rides the same
// file as role policy, so a bad publish can now reach observatory cost
// accounting without a rebuild. Before M4 that was impossible — the embedded
// copy was authoritative and a release gated every change.
//
// Validate is the mitigation, and it deliberately covers pricing rather than
// only `roles:`. A validator that checked role wiring and waved pricing through
// would guard the new feature while leaving the newly-exposed surface open,
// which is the more expensive of the two failures: a broken role fails loudly at
// resolution, a wrong price is silently wrong on every run until an invoice.

// Validate reports every problem in a registry, not just the first, so one
// publish attempt surfaces one complete fix list.
func (c *ModelsConfig) Validate() error {
	var problems []string

	if len(c.Models) == 0 {
		problems = append(problems, "registry declares no models at all")
	}

	names := make([]string, 0, len(c.Models))
	for n := range c.Models {
		names = append(names, n)
	}
	sort.Strings(names)

	for _, name := range names {
		m := c.Models[name]
		if strings.TrimSpace(m.APIName) == "" {
			problems = append(problems, fmt.Sprintf("model %q has no api_name", name))
		}
		if strings.TrimSpace(m.Provider) == "" {
			problems = append(problems, fmt.Sprintf("model %q has no provider", name))
		}
		// Pricing: negative is always wrong. Zero is legitimate (local ollama
		// rows genuinely cost nothing), so it is NOT an error — flagging it
		// would train publishers to ignore this validator.
		if m.Pricing.InputPer1K < 0 || m.Pricing.OutputPer1K < 0 {
			problems = append(problems, fmt.Sprintf(
				"model %q has negative pricing (input %g, output %g) — cost accounting reads this",
				name, m.Pricing.InputPer1K, m.Pricing.OutputPer1K))
		}
		if dm := strings.ToLower(strings.TrimSpace(m.DefaultMicrorag)); dm != "" && dm != "on" && dm != "off" {
			problems = append(problems, fmt.Sprintf(
				"model %q has invalid default_microrag %q (want \"on\", \"off\", or empty)",
				name, m.DefaultMicrorag))
		}
	}

	problems = append(problems, c.validateAILANGProfiles(names)...)
	problems = append(problems, c.validateMotokoProfiles(names)...)
	problems = append(problems, c.validateAliases()...)
	problems = append(problems, c.validateOpenRouterProvider(names)...)

	// Roles must name models the registry actually has. A chain pointing at a
	// deleted row is exactly the publish this validator exists to stop: it
	// resolves to nothing at the moment an agent needs a model.
	roles := make([]string, 0, len(c.Roles))
	for r := range c.Roles {
		roles = append(roles, r)
	}
	sort.Strings(roles)
	for _, role := range roles {
		chain := c.Roles[role]
		if len(chain) == 0 {
			problems = append(problems, fmt.Sprintf("role %q has an empty chain", role))
			continue
		}
		for _, friendly := range chain {
			if _, err := c.GetModel(friendly); err != nil {
				problems = append(problems, fmt.Sprintf(
					"role %q names %q, which is not a model in this registry", role, friendly))
				continue
			}
			if _, _, err := c.GetExecutorForModel(friendly); err != nil {
				problems = append(problems, fmt.Sprintf(
					"role %q names %q, which cannot run as an agent: %v", role, friendly, err))
			}
		}
	}

	if len(problems) > 0 {
		return fmt.Errorf("registry failed validation (%d problems):\n  - %s",
			len(problems), strings.Join(problems, "\n  - "))
	}
	return nil
}

// validateOpenRouterProvider: an openrouter_provider block applies to every row
// that shares its api_name, so two rows declaring different blocks would make
// routing depend on map iteration order. Only openrouter rows may carry one.
func (c *ModelsConfig) validateMotokoProfiles(names []string) []string {
	var problems []string
	for _, name := range names {
		m := c.Models[name]
		cli := ""
		if m.AgentCLI != nil {
			cli = strings.TrimSpace(*m.AgentCLI)
		}
		prof := strings.TrimSpace(m.MotokoProfile)
		if cli == "motoko" && prof == "" {
			problems = append(problems, fmt.Sprintf(
				"model %q sets agent_cli=\"motoko\" without an explicit motoko_profile (Motoko Mission Clause 4 forbids implicit defaulting to dogfood)",
				name))
		} else if cli != "motoko" && prof != "" {
			if cli == "" {
				cli = "<none>"
			}
			problems = append(problems, fmt.Sprintf(
				"model %q sets motoko_profile=%q with agent_cli=%s (only agent_cli=\"motoko\" uses motoko_profile)",
				name, prof, cli))
		}
	}
	return problems
}

func (c *ModelsConfig) validateOpenRouterProvider(names []string) []string {
	var problems []string
	seen := map[string]string{} // api_name -> row that set it
	for _, name := range names {
		m := c.Models[name]
		if len(m.OpenRouterProvider) == 0 {
			continue
		}
		if m.Provider != "openrouter" {
			problems = append(problems, fmt.Sprintf("model %q sets openrouter_provider but its provider is %q", name, m.Provider))
			continue
		}
		if prev, ok := seen[m.APIName]; ok {
			if fmt.Sprint(c.Models[prev].OpenRouterProvider) != fmt.Sprint(m.OpenRouterProvider) {
				problems = append(problems, fmt.Sprintf("models %q and %q both set openrouter_provider for api_name %q with different values — set it on one row", prev, name, m.APIName))
			}
			continue
		}
		seen[m.APIName] = name
	}
	return problems
}

// validateAILANGProfiles refuses a suggestion with no measurement behind it, so
// a hand-typed prompt choice cannot pass as an onboarding result.
func (c *ModelsConfig) validateAILANGProfiles(names []string) []string {
	var problems []string
	for _, name := range names {
		p := c.Models[name].AILANGProfile
		if p == nil {
			continue
		}
		if p.MeasuredOn == "" {
			problems = append(problems, fmt.Sprintf("model %q: ailang_profile has no measured_on", name))
		}
		prompts := make([]string, 0, len(p.FirstTryPct))
		for prompt := range p.FirstTryPct {
			prompts = append(prompts, prompt)
		}
		sort.Strings(prompts)
		for _, prompt := range prompts {
			if pct := p.FirstTryPct[prompt]; pct < 0 || pct > 100 || p.Runs[prompt] <= 0 {
				problems = append(problems, fmt.Sprintf(
					"model %q: ailang_profile prompt %q has %d%% over %d runs", name, prompt, pct, p.Runs[prompt]))
			}
		}
		if _, measured := p.FirstTryPct[p.SuggestedPrompt]; p.SuggestedPrompt != "" && !measured {
			problems = append(problems, fmt.Sprintf(
				"model %q: ailang_profile suggests %q, which it did not measure", name, p.SuggestedPrompt))
		}
	}
	return problems
}
