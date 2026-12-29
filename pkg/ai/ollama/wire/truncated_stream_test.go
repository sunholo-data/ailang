package wire

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// replyTransport answers every request with one canned 200 reply, without a
// socket.
type replyTransport struct{ body io.Reader }

func (rt replyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{},
		Body:       io.NopCloser(rt.body),
		Request:    r,
	}, nil
}

func cannedClient(t *testing.T, body io.Reader) *Client {
	t.Helper()
	c, err := NewClient(&url.URL{Scheme: "http", Host: "ollama.test"}, &http.Client{Transport: replyTransport{body}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// streamCalls runs the same canned reply through both streaming endpoints and
// reports how many chunks the callback saw.
var streamCalls = map[string]func(context.Context, *Client) (int, error){
	"generate": func(ctx context.Context, c *Client) (int, error) {
		n := 0
		err := c.Generate(ctx, &GenerateRequest{}, func(GenerateResponse) error { n++; return nil })
		return n, err
	},
	"chat": func(ctx context.Context, c *Client) (int, error) {
		n := 0
		err := c.Chat(ctx, &ChatRequest{}, func(ChatResponse) error { n++; return nil })
		return n, err
	},
}

// A 2xx reply that ends cleanly before its done chunk is a cut-off answer. It
// must not reach the caller as a complete one (#2215).
func TestStreamWithoutDoneChunkIsTruncated(t *testing.T) {
	cases := []struct {
		name, body string
		chunks     int
		truncated  bool
	}{
		{"no done chunk", `{"done":false}` + "\n" + `{"done":false}` + "\n", 2, true},
		{"done field absent", `{"model":"m"}` + "\n", 1, true},
		{"done chunk last", `{"done":false}` + "\n" + `{"done":true}` + "\n", 2, false},
		{"done chunk without newline", `{"done":true}`, 1, false},
	}
	for endpoint, call := range streamCalls {
		for _, tc := range cases {
			t.Run(endpoint+"/"+tc.name, func(t *testing.T) {
				n, err := call(context.Background(), cannedClient(t, strings.NewReader(tc.body)))
				if n != tc.chunks {
					t.Errorf("callback saw %d chunks, want %d", n, tc.chunks)
				}
				if !tc.truncated {
					if err != nil {
						t.Fatalf("complete reply: err = %v", err)
					}
					return
				}
				if !errors.Is(err, ErrTruncatedStream) || !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("err = %v, want ErrTruncatedStream wrapping io.ErrUnexpectedEOF", err)
				}
			})
		}
	}
}

// cancelAtEOF cancels the call's context as the body ends, then reports a
// clean end of stream.
type cancelAtEOF struct {
	io.Reader
	cancel context.CancelFunc
}

func (r cancelAtEOF) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		r.cancel()
	}
	return n, err
}

// When the context ended the stream, the context error is the cause, so a
// timeout keeps classifying as a timeout.
func TestStreamCutByContextReportsContextError(t *testing.T) {
	for endpoint, call := range streamCalls {
		t.Run(endpoint, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			body := cancelAtEOF{strings.NewReader(`{"done":false}` + "\n"), cancel}
			_, err := call(ctx, cannedClient(t, body))
			if !errors.Is(err, context.Canceled) || errors.Is(err, ErrTruncatedStream) {
				t.Fatalf("err = %v, want context.Canceled", err)
			}
		})
	}
}

// The line limit is part of the SDK contract: 8 MB decimal. The sizes are
// literals, so a change to maxLineBytes fails here.
func TestStreamLineLimitIsEightMegabytes(t *testing.T) {
	line := func(size int) io.Reader {
		const head, tail = `{"done":true,"pad":"`, `"}`
		return strings.NewReader(head + strings.Repeat("a", size-len(head)-len(tail)) + tail + "\n")
	}
	for endpoint, call := range streamCalls {
		t.Run(endpoint, func(t *testing.T) {
			if _, err := call(context.Background(), cannedClient(t, line(7_999_999))); err != nil {
				t.Errorf("7,999,999-byte line: err = %v, want ok", err)
			}
			if _, err := call(context.Background(), cannedClient(t, line(8_000_000))); !errors.Is(err, bufio.ErrTooLong) {
				t.Errorf("8,000,000-byte line: err = %v, want bufio.ErrTooLong", err)
			}
		})
	}
}
