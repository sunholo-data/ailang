package openrouter

import (
	"net/http"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// TransportTarget implements ai.TransportProvider so std/ai/transport can
// dispatch host-keyed, origin-confined requests to this OpenRouter client.
func (c *Client) TransportTarget() ai.TransportTarget {
	return ai.TransportTarget{
		Provider:   "openrouter",
		BaseURL:    c.baseURL,
		HTTPClient: c.httpClient,
		AuthHeaders: func() (http.Header, error) {
			return c.requestHeaders(nil), nil
		},
	}
}
