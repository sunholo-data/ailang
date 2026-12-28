package anthropic

import (
	"net/http"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// TransportTarget implements ai.TransportProvider so std/ai/transport can
// dispatch host-keyed, origin-confined requests to this Anthropic client.
func (c *Client) TransportTarget() ai.TransportTarget {
	return ai.TransportTarget{
		Provider:   "anthropic",
		BaseURL:    c.baseURL,
		HTTPClient: c.httpClient,
		AuthHeaders: func() (http.Header, error) {
			h := make(http.Header)
			c.applyAuthHeaders(h)
			return h, nil
		},
	}
}
