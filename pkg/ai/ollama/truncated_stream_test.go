package ollama

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/ollama/wire"
)

type cannedTransport string

func (body cannedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(string(body))),
		Request:    r,
	}, nil
}

// A reply cut off before its done chunk must fail the call as a retryable
// connection failure. It used to return the partial text with finish reason
// "stop" and zero tokens (#2215).
func TestTruncatedReplyIsARetryableConnectionFailure(t *testing.T) {
	cases := map[string]struct {
		body string
		call func(context.Context, *Client) (*ai.Response, error)
	}{
		"generate": {
			`{"model":"m","response":"half an ans","done":false}` + "\n",
			func(ctx context.Context, c *Client) (*ai.Response, error) {
				return c.Generate(ctx, &ai.Request{Model: "ollama/m", UserPrompt: "hi"})
			},
		},
		"step": {
			`{"model":"m","message":{"role":"assistant","content":"half an ans"},"done":false}` + "\n",
			func(ctx context.Context, c *Client) (*ai.Response, error) {
				return c.Step(ctx, &ai.Request{Model: "ollama/m", Messages: []ai.Message{{Role: "user", Content: "hi"}}})
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			parityEnv(t, nil)
			wc, err := wire.NewClient(&url.URL{Scheme: "http", Host: "ollama.test"}, &http.Client{Transport: cannedTransport(tc.body)})
			if err != nil {
				t.Fatal(err)
			}
			resp, err := tc.call(context.Background(), &Client{client: wc, endpoint: "http://ollama.test"})
			if err == nil {
				t.Fatalf("truncated reply returned as a complete answer: %+v", resp)
			}
			if got := ai.ClassifyError(err); got.Code != ai.CodeConnectionFailed || !ai.ShouldRetry(err) {
				t.Errorf("err = %v: code %s, retry %v; want a retryable %s", err, got.Code, ai.ShouldRetry(err), ai.CodeConnectionFailed)
			}
		})
	}
}
