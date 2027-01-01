package motoko

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// warnCompactionModel flags a common copied-profile mistake (#3012) before
// the first costly turn. A separate summarizer can be intentional, so leave
// model selection to Motoko and never probe a profile-supplied endpoint.
func warnCompactionModel(repo, profile, model string, warn io.Writer) {
	if repo == "" || !filepath.IsLocal(profile) || !isOllamaModel(model) {
		return
	}
	path := filepath.Join(repo, ".motoko", "config", profile, "compaction_ai.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return // Optional extension config.
	}
	if err != nil {
		fmt.Fprintf(warn, "[motoko] WARNING: cannot check compaction model for %q: %v\n", model, err)
		return
	}
	var cfg struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		fmt.Fprintf(warn, "[motoko] WARNING: invalid %q for agent model %q: %v\n", path, model, err)
		return
	}
	if pin := strings.TrimSpace(cfg.Model); pin != "" && pin != model {
		fmt.Fprintf(warn, "[motoko] WARNING: profile %q compaction_ai.json pins %q while the agent uses %q. Check that the compaction model is available or update the pin before running long tasks.\n", profile, pin, model)
	}
}
