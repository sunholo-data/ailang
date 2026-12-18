package ollama

import (
	"context"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/ai/ollama/wire"
)

// supportsVision probes Ollama's /api/tags endpoint to determine whether the
// selected model tag advertises both "completion" and "vision" capabilities.
//
// Requiring both "completion" and "vision" prevents embedding-only multimodal
// models (e.g. embeddinggemma-2 with ["embedding","vision","audio"]) from
// passing the generation vision gate. Missing capabilities fields, unknown
// tags, or tags without both capabilities return (false, nil) so callers fail
// loudly with ModelNoVision rather than optimistically passing images through.
// Transport or decode errors from /api/tags return a non-retryable CodeInternal
// AIError and never yield a positive vision verdict.
func (c *Client) supportsVision(ctx context.Context, model string) (bool, error) {
	target := bareModel(model)
	list, err := c.client.List(ctx)
	if err != nil {
		return false, ai.NewAIError(
			ai.CodeInternal,
			fmt.Sprintf("ollama: failed to probe model capabilities for %q via /api/tags: %v", target, err),
			false,
		)
	}
	if list == nil {
		return false, nil
	}
	for _, m := range list.Models {
		if modelMatchesTag(m, target) {
			return hasCompletionAndVision(m.Capabilities), nil
		}
	}
	return false, nil
}

func modelMatchesTag(m wire.ListModelResponse, target string) bool {
	if target == "" {
		return false
	}
	if m.Name == target || m.Model == target {
		return true
	}
	if !strings.Contains(target, ":") {
		withLatest := target + ":latest"
		return m.Name == withLatest || m.Model == withLatest
	}
	return false
}

func hasCompletionAndVision(caps []string) bool {
	var hasCompletion, hasVision bool
	for _, capName := range caps {
		if strings.EqualFold(capName, "completion") {
			hasCompletion = true
		} else if strings.EqualFold(capName, "vision") {
			hasVision = true
		}
	}
	return hasCompletion && hasVision
}
