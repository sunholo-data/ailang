package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_analysis"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
	"github.com/sunholo-data/ailang/pkg/modelreg"
)

// runEvalPaired emits a PAIRED comparison of two A/B arms as JSON, or (with
// --kpi) the three-harness Motoko vs Pi vs OpenCode KPI comparison over one or
// more result directories within a stated time window.
func runEvalPaired() {
	os.Exit(executeEvalPaired(os.Args[2:], os.Stdout, os.Stderr))
}

func executeEvalPaired(rawArgs []string, stdout, stderr io.Writer) int {
	return eval_analysis.ExecuteEvalPaired(rawArgs, stdout, stderr, eval_analysis.EvalPairedCLIDeps{
		RegisterJSONFlags:  registerJSONOnlyOutputFlags,
		ParseFlags:         parseNormalizedFlags,
		APINameResolver:    openRouterAPIName,
		SpanFetcherFactory: observatorySpanFetcher,
	})
}

// openRouterAPIName resolves an arm's registry name to the api_name its
// Broadcast traces are filed under.
func openRouterAPIName(model string) (string, bool) {
	if err := eval_harness.InitModelsConfig(); err != nil || modelreg.GlobalModelsConfig == nil {
		return "", false
	}
	m, err := modelreg.GlobalModelsConfig.GetModel(model)
	if err != nil || m.Provider != "openrouter" || m.APIName == "" {
		return "", false
	}
	return m.APIName, true
}

// observatorySpanFetcher reads LLM Generation spans for one model from the
// observatory's spans API.
func observatorySpanFetcher(base string) eval_analysis.SpanFetcher {
	client := &http.Client{Timeout: 3 * time.Minute}
	return func(ctx context.Context, apiName string, start, end time.Time, limit int) ([]map[string]any, error) {
		q := url.Values{}
		q.Set("model", apiName)
		q.Set("limit", fmt.Sprint(limit))
		q.Set("start_after", start.UTC().Format(time.RFC3339))
		q.Set("start_before", end.UTC().Format(time.RFC3339))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/observatory/spans?"+q.Encode(), nil)
		if err != nil {
			return nil, err
		}
		resp, err := dashboardDo(client, req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusServiceUnavailable {
			return nil, fmt.Errorf("observatory returned %s — the dashboard requires a credential: set %s to its COORDINATOR_API_KEY", resp.Status, config.EnvDashboardToken)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("observatory returned %s", resp.Status)
		}
		var spans []struct {
			Name       string         `json:"name"`
			Attributes map[string]any `json:"attributes"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&spans); err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(spans))
		for _, s := range spans {
			if s.Name == "LLM Generation" {
				out = append(out, s.Attributes)
			}
		}
		if len(spans) == limit && len(out) < limit {
			// The page was full: report it as full so the caller splits it.
			for len(out) < limit {
				out = append(out, map[string]any{})
			}
		}
		return out, nil
	}
}
