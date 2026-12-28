package gemini

import (
	"net/http"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// TransportTarget implements ai.TransportProvider so std/ai/transport can
// dispatch host-keyed, origin-confined requests to this Gemini client.
func (c *Client) TransportTarget() ai.TransportTarget {
	return ai.TransportTarget{
		Provider:   "gemini",
		BaseURL:    c.baseURL,
		HTTPClient: c.httpClient,
		AuthHeaders: func() (http.Header, error) {
			return c.authHeaders()
		},
	}
}
