package configdriven

import (
	"context"
	"net/http"

	"github.com/sunholo-data/ailang/pkg/ai"
)

var _ ai.TransportProvider = (*Provider)(nil)

// TransportTarget implements ai.TransportProvider so [[ai_provider]] routes
// (including schema v2 request_shape = "package") can dispatch host-keyed,
// origin-confined requests through std/ai/transport.
func (p *Provider) TransportTarget() ai.TransportTarget {
	var allowed []string
	if len(p.spec.AllowedPaths) > 0 {
		allowed = append([]string(nil), p.spec.AllowedPaths...)
	}
	return ai.TransportTarget{
		Provider:     p.spec.Name,
		BaseURL:      p.spec.Endpoint,
		HTTPClient:   p.httpClient,
		AllowedPaths: allowed,
		AuthHeaders: func() (http.Header, error) {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, p.spec.Endpoint, nil)
			if err != nil {
				return nil, err
			}
			if err := applyAuth(context.Background(), req, nil, p.spec, p.authCache, p.envLookup); err != nil {
				return nil, err
			}
			return req.Header.Clone(), nil
		},
	}
}
