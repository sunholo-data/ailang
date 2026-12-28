package factory

import (
	"net/http"
	"time"

	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/riglease"
)

const defaultOpenAIBaseURL = "https://api.openai.com/v1"

// bearerTransport constructs a TransportTarget for OpenAI-compatible clients
// built by factory.New (openai, lyceum, zai) without modifying pkg/ai/openai.
func bearerTransport(provider, baseURL, apiKey string, timeout time.Duration) *ai.TransportTarget {
	if baseURL == "" {
		baseURL = defaultOpenAIBaseURL
	}
	hc := ai.NewDefaultHTTPClient()
	if timeout > 0 {
		cp := *hc
		cp.Timeout = timeout
		hc = &cp
	}
	hc = riglease.WithLease(hc)
	return &ai.TransportTarget{
		Provider:   provider,
		BaseURL:    baseURL,
		HTTPClient: hc,
		AuthHeaders: func() (http.Header, error) {
			h := make(http.Header)
			if apiKey != "" {
				h.Set("Authorization", "Bearer "+apiKey)
			}
			return h, nil
		},
	}
}

func fromTransportProvider(p ai.Provider) *ai.TransportTarget {
	if tp, ok := p.(ai.TransportProvider); ok {
		t := tp.TransportTarget()
		return &t
	}
	return nil
}
