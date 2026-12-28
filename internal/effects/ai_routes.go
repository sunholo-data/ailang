package effects

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// aiRoute holds an explicitly configured secondary provider handler and its
// optional model resolver (#1536, M-AI-PROVIDER-SURFACE-V1-2).
type aiRoute struct {
	provider string
	handler  AIHandler
	resolver ModelResolver
}

// RouteModelLookup resolves a friendly/models.yml name to (provider, apiName, ok).
// Injected by cmd/ailang so internal/effects never imports internal/modelreg.
type RouteModelLookup func(model string) (provider string, apiName string, ok bool)

// normalizeRouteProvider canonicalizes provider route keys (e.g. "google" -> "gemini").
func normalizeRouteProvider(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "google" {
		return "gemini"
	}
	return p
}

// WithPrimaryProvider records the primary bound handler's provider key so
// explicit prefixes (e.g. "openrouter/vendor/model") and models.yml lookups
// match the primary handler unambiguously when secondary routes exist.
func (c *AIContext) WithPrimaryProvider(provider string) *AIContext {
	c.primaryProvider = normalizeRouteProvider(provider)
	return c
}

// WithProviderHandler registers an explicitly configured secondary provider
// handler for multi-provider routing (#1536). Returns the receiver for chaining.
func (c *AIContext) WithProviderHandler(provider string, handler AIHandler, resolver ModelResolver) *AIContext {
	key := normalizeRouteProvider(provider)
	if key == "" || handler == nil {
		return c
	}
	if c.routes == nil {
		c.routes = make(map[string]aiRoute)
	}
	c.routes[key] = aiRoute{
		provider: key,
		handler:  handler,
		resolver: resolver,
	}
	return c
}

// WithRouteModelLookup attaches a read-only models.yml lookup snapshot used to
// route friendly names across configured providers without importing modelreg.
func (c *AIContext) WithRouteModelLookup(fn RouteModelLookup) *AIContext {
	c.routeModelLookup = fn
	return c
}

// copyRoutesTo propagates route configuration from a lazy wrapper onto its
// initialized target context.
func (c *AIContext) copyRoutesTo(target *AIContext) {
	if c.primaryProvider != "" && target.primaryProvider == "" {
		target.primaryProvider = c.primaryProvider
	}
	if len(c.routes) > 0 {
		if target.routes == nil {
			target.routes = make(map[string]aiRoute, len(c.routes))
		}
		for k, r := range c.routes {
			target.routes[k] = r
		}
	}
	if c.routeModelLookup != nil && target.routeModelLookup == nil {
		target.routeModelLookup = c.routeModelLookup
	}
	c.copyTransportTo(target)
}

func (c *AIContext) configuredRouteProviders() []string {
	seen := make(map[string]struct{}, len(c.routes)+1)
	if c.primaryProvider != "" {
		seen[c.primaryProvider] = struct{}{}
	}
	for k := range c.routes {
		seen[k] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func splitExplicitProviderPrefix(model string) (provider, rest string, ok bool) {
	if i := strings.IndexByte(model, ':'); i > 0 {
		return model[:i], model[i+1:], true
	}
	if i := strings.IndexByte(model, '/'); i > 0 {
		return model[:i], model[i+1:], true
	}
	return "", "", false
}

// withoutPrimaryPrefix removes "<provider>:" when it names the primary provider.
// Only the colon form is unambiguous: "openrouter/auto" is a model's real name.
func (c *AIContext) withoutPrimaryPrefix(model string) string {
	prefix, rest, ok := strings.Cut(model, ":")
	if !ok || rest == "" || c.primaryProvider == "" || normalizeRouteProvider(prefix) != c.primaryProvider {
		return model
	}
	return rest
}

func stripModelForProvider(normProvider, rawModel, rest string) string {
	// OpenRouter expects vendor/model slugs (strip only the explicit openrouter prefix).
	// Other providers receive the suffix after <provider>/ or <provider>:.
	return rest
}

// resolveRoute picks the handler and api_name for a per-call model string:
//  1. Empty model → primary handler.
//  2. Explicit <provider>/<model> or <provider>:<model> matching a route or primary.
//  3. models.yml friendly name matching primary or a configured route.
//  4. Existing primary modelResolver fallback (preserving legacy behavior and
//     OPENAI_BASE_URL passthrough when no routes are configured).
func (c *AIContext) resolveRoute(model string) (AIHandler, string, error) {
	if model == "" {
		return c.handler, "", nil
	}
	if len(c.routes) == 0 {
		m, err := c.resolveModel(model)
		return c.handler, m, err
	}

	// 2. Explicit <provider>/<rest> or <provider>:<rest> prefix.
	if prefix, rest, ok := splitExplicitProviderPrefix(model); ok && rest != "" {
		key := normalizeRouteProvider(prefix)
		if r, found := c.routes[key]; found {
			chosen := stripModelForProvider(key, model, rest)
			if r.resolver != nil {
				resolved, err := r.resolver(chosen)
				if err != nil {
					return nil, "", err
				}
				return r.handler, resolved, nil
			}
			return r.handler, chosen, nil
		}
		if c.primaryProvider != "" && key == c.primaryProvider {
			chosen := stripModelForProvider(key, model, rest)
			resolved, err := c.resolveModel(chosen)
			if err != nil {
				return nil, "", err
			}
			return c.handler, resolved, nil
		}
	}

	// 3. models.yml lookup across primary and configured routes.
	if c.routeModelLookup != nil {
		if provider, apiName, ok := c.routeModelLookup(model); ok {
			key := normalizeRouteProvider(provider)
			if c.primaryProvider != "" && key == c.primaryProvider {
				return c.handler, apiName, nil
			}
			if r, found := c.routes[key]; found {
				return r.handler, apiName, nil
			}
			// Fall back to primary resolver only if it explicitly allows passthrough
			// (e.g. OPENAI_BASE_URL); otherwise return a route-aware ModelNotAllowed.
			if c.modelResolver != nil {
				if resolved, err := c.modelResolver(model); err == nil {
					return c.handler, resolved, nil
				}
			}
			return nil, "", ai.NewAIError(ai.CodeModelNotAllowed, fmt.Sprintf(
				"per-call model %q resolves to provider %q, which is not configured (configured providers: %s; add --ai-route %s=<model>)",
				model, provider, strings.Join(c.configuredRouteProviders(), ", "), key), false)
		}
	}

	// 4. Primary resolver fallback (unknown api_name passes through to primary,
	// or primary rejects cross-provider names).
	resolved, err := c.resolveModel(model)
	return c.handler, resolved, err
}

// resolveImageRoute inspects options JSON for an optional "model" key, routes
// to the matching handler, and rewrites the options "model" field when resolved.
func (c *AIContext) resolveImageRoute(options string) (AIHandler, string, error) {
	if len(c.routes) == 0 {
		rewritten, err := c.resolveImageOptions(options)
		return c.handler, rewritten, err
	}
	opts := ai.ParseImageOptions(options)
	if opts == nil || opts.Model == "" {
		return c.handler, options, nil
	}
	handler, resolved, err := c.resolveRoute(opts.Model)
	if err != nil {
		return nil, "", err
	}
	if resolved == opts.Model {
		return handler, options, nil
	}
	rewritten, err := ai.SetImageOptionsModel(options, resolved)
	return handler, rewritten, err
}

// resolveOptionsModelRoute routes calls that carry an optional "model" string
// inside a JSON options object (callMediaResult, callSpeech, callSpeechWithUsage).
func (c *AIContext) resolveOptionsModelRoute(model, options string) (AIHandler, string, error) {
	if model == "" || len(c.routes) == 0 {
		return c.handler, options, nil
	}
	handler, resolved, err := c.resolveRoute(model)
	if err != nil {
		return nil, "", err
	}
	if resolved == model {
		return handler, options, nil
	}
	rewritten, err := ai.SetImageOptionsModel(options, resolved)
	return handler, rewritten, err
}
