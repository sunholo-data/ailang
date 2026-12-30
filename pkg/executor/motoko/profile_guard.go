package motoko

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// requireProfileInRepo refuses a run whose profile does not exist in the motoko
// checkout, contains invalid JSON, or loads `compaction_ai` without an explicit
// positive `agent.context_limit` (Motoko Mission Queue Row 22a + Clause 4).
//
//   - Unknown profiles: motoko resolves an unknown profile to defaults SILENTLY
//     (extensions.order=[]), so a models.yml entry naming a profile the checkout
//     lacks runs a different harness than it claims (measured 2026-10-02 on
//     ollama_fmt / ollama_docs / ollama_dp7).
//   - Blind compaction: motoko's static model catalogue omits fleet and local
//     eval models, so a profile loading `compaction_ai` without a positive
//     `agent.context_limit` resolves `context_limit=0` (`profile_key_absent` /
//     `catalogue_absent`) and runs compaction blind.
//
// Only a checkout that has profiles at all (<repo>/.motoko/config) is judged.
// An undiscovered repo is HealthCheck's problem, not this guard's, and the
// unit tests' fake repos carry no config tree.
func requireProfileInRepo(repo, profile string) error {
	if repo == "" || profile == "" {
		return nil
	}
	configRoot := filepath.Join(repo, ".motoko", "config")
	if fi, err := os.Stat(configRoot); err != nil || !fi.IsDir() {
		return nil
	}
	profileConfig := filepath.Join(configRoot, profile, "config.json")
	raw, err := os.ReadFile(profileConfig)
	if err != nil {
		return fmt.Errorf("motoko profile %q does not exist in %s (no %s); motoko would silently run defaults — add the profile to the motoko checkout or fix motoko_profile in models.yml",
			profile, repo, profileConfig)
	}
	var cfg struct {
		Agent struct {
			ContextLimit *int `json:"context_limit"`
		} `json:"agent"`
		Extensions struct {
			Order []string `json:"order"`
		} `json:"extensions"`
	}
	if jerr := json.Unmarshal(raw, &cfg); jerr != nil {
		return fmt.Errorf("motoko profile %q has invalid JSON in %s: %w", profile, profileConfig, jerr)
	}
	if slices.Contains(cfg.Extensions.Order, "compaction_ai") {
		if cfg.Agent.ContextLimit == nil || *cfg.Agent.ContextLimit <= 0 {
			return fmt.Errorf("motoko profile %q loads compaction_ai without a positive agent.context_limit in %s; context_limit would resolve to 0 for uncatalogued eval models so compaction runs blind (Row 22a)",
				profile, profileConfig)
		}
	}
	return nil
}
