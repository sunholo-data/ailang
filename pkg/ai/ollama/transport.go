package ollama

import (
	"net/http"

	"github.com/sunholo-data/ailang/pkg/ai"
)

// TransportTarget implements ai.TransportProvider so std/ai/transport can
// dispatch origin-confined requests to this Ollama daemon client.
func (c *Client) TransportTarget() ai.TransportTarget {
	baseURL := c.endpoint
	var hc *http.Client
	if c.client != nil {
		if u := c.client.BaseURL(); u != "" {
			baseURL = u
		}
		hc = c.client.HTTPClient()
	}
	return ai.TransportTarget{
		Provider:    "ollama",
		BaseURL:     baseURL,
		HTTPClient:  hc,
		AuthHeaders: func() (http.Header, error) { return make(http.Header), nil },
	}
}
