package messaging

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ai"
	"github.com/sunholo-data/ailang/internal/config"
)

func TestOllamaEmbedder_EmbedBatch(t *testing.T) {
	t.Setenv(config.EnvRigLease, "")
	t.Setenv(config.EnvOllamaHost, "")

	t.Run("single HTTP request for N <= 64 texts", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if r.URL.Path != "/api/embed" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			var req struct {
				Model string   `json:"model"`
				Input []string `json:"input"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode request: %v", err)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			embs := make([][]float32, len(req.Input))
			for i, s := range req.Input {
				embs[i] = []float32{float32(i + 1), float32(len(s))}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model":      req.Model,
				"embeddings": embs,
			})
		}))
		defer srv.Close()

		e, err := NewOllamaEmbedder(OllamaConfig{Model: "embeddinggemma", Endpoint: srv.URL, Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}

		// Empty input makes 0 HTTP calls.
		empty, err := e.EmbedBatch(nil)
		if err != nil || len(empty) != 0 {
			t.Fatalf("empty batch: got %v, %v", empty, err)
		}
		if calls.Load() != 0 {
			t.Fatalf("empty batch made %d HTTP calls, want 0", calls.Load())
		}

		texts := []string{"alpha", "beta", "gamma", "delta"}
		got, err := e.EmbedBatch(texts)
		if err != nil {
			t.Fatalf("EmbedBatch: %v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("got %d HTTP calls, want 1", calls.Load())
		}
		if len(got) != len(texts) {
			t.Fatalf("len(got) = %d, want %d", len(got), len(texts))
		}
		for i, s := range texts {
			if got[i][0] != float32(i+1) || got[i][1] != float32(len(s)) {
				t.Errorf("got[%d] = %v, want [%v %v]", i, got[i], i+1, len(s))
			}
		}
	})

	t.Run("chunks over batch limit of 64", func(t *testing.T) {
		var calls atomic.Int32
		var sizes []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			var req struct {
				Input []string `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			sizes = append(sizes, len(req.Input))
			embs := make([][]float32, len(req.Input))
			for i, s := range req.Input {
				var idx int
				_, _ = fmt.Sscanf(s, "item-%d", &idx)
				embs[i] = []float32{float32(idx)}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
		}))
		defer srv.Close()

		e, err := NewOllamaEmbedder(OllamaConfig{Model: "embeddinggemma", Endpoint: srv.URL, Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		texts := make([]string, 70)
		for i := range texts {
			texts[i] = fmt.Sprintf("item-%d", i)
		}
		got, err := e.EmbedBatch(texts)
		if err != nil {
			t.Fatalf("EmbedBatch: %v", err)
		}
		if calls.Load() != 2 || len(sizes) != 2 || sizes[0] != 64 || sizes[1] != 6 {
			t.Fatalf("calls=%d sizes=%v, want 2 calls [64 6]", calls.Load(), sizes)
		}
		for i := range texts {
			if got[i][0] != float32(i) {
				t.Fatalf("got[%d] = %v, want [%d]", i, got[i], i)
			}
		}
	})

	t.Run("mixed short and long texts preserve order and average chunks", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			var req struct {
				Input []string `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			embs := make([][]float32, len(req.Input))
			for i := range req.Input {
				// Return [i+1, (i+1)*10] so averaging is easy to verify.
				v := float32(i + 1)
				embs[i] = []float32{v, v * 10}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
		}))
		defer srv.Close()

		e, err := NewOllamaEmbedder(OllamaConfig{Model: "embeddinggemma", Endpoint: srv.URL, Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		long := strings.Repeat("Paragraph one is here.\n\n", 300) // > MaxChunkSize (2 chunks)
		chunks := chunkText(long, MaxChunkSize)
		if len(chunks) != 2 {
			t.Fatalf("expected 2 chunks for long text, got %d", len(chunks))
		}
		got, err := e.EmbedBatch([]string{"short-0", long, "short-2"})
		if err != nil {
			t.Fatalf("EmbedBatch: %v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("got %d HTTP calls, want 1", calls.Load())
		}
		// Flat inputs: [short-0 (idx 0 -> [1,10]), long-chunk-0 (idx 1 -> [2,20]), long-chunk-1 (idx 2 -> [3,30]), short-2 (idx 3 -> [4,40])]
		if len(got) != 3 {
			t.Fatalf("len(got) = %d, want 3", len(got))
		}
		if got[0][0] != 1 || got[0][1] != 10 {
			t.Errorf("got[0] = %v, want [1 10]", got[0])
		}
		if got[1][0] != 2.5 || got[1][1] != 25 {
			t.Errorf("got[1] = %v, want [2.5 25]", got[1])
		}
		if got[2][0] != 4 || got[2][1] != 40 {
			t.Errorf("got[2] = %v, want [4 40]", got[2])
		}
	})

	t.Run("count mismatch returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embeddings": [][]float32{{1, 2}},
			})
		}))
		defer srv.Close()

		e, err := NewOllamaEmbedder(OllamaConfig{Model: "embeddinggemma", Endpoint: srv.URL, Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.EmbedBatch([]string{"a", "b"}); err == nil || !strings.Contains(err.Error(), "count mismatch") {
			t.Fatalf("want count mismatch error, got %v", err)
		}
	})
}

func TestOpenAIEmbedder_EmbedBatch(t *testing.T) {
	t.Run("single HTTP request and out-of-order index reordering", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if r.Header.Get("Authorization") != "Bearer test-key" {
				t.Errorf("unexpected auth header: %q", r.Header.Get("Authorization"))
			}
			var req struct {
				Model string   `json:"model"`
				Input []string `json:"input"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode: %v", err)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			// Return items in reversed index order to test reordering.
			data := make([]openaiEmbedData, len(req.Input))
			for i := range req.Input {
				origIdx := len(req.Input) - 1 - i
				data[i] = openaiEmbedData{
					Index:     origIdx,
					Embedding: []float32{float32(origIdx + 10)},
				}
			}
			_ = json.NewEncoder(w).Encode(openaiEmbedResponse{Data: data})
		}))
		defer srv.Close()

		e, err := NewOpenAIEmbedder(OpenAIEmbedConfig{APIKey: "test-key", Model: "text-embedding-3-small", Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		e.embedURL = srv.URL + "/v1/embeddings"

		if empty, err := e.EmbedBatch(nil); err != nil || len(empty) != 0 || calls.Load() != 0 {
			t.Fatalf("empty batch: got %v, %v, calls=%d", empty, err, calls.Load())
		}

		got, err := e.EmbedBatch([]string{"one", "two", "three"})
		if err != nil {
			t.Fatalf("EmbedBatch: %v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("got %d HTTP calls, want 1", calls.Load())
		}
		for i, want := range []float32{10, 11, 12} {
			if len(got[i]) != 1 || got[i][0] != want {
				t.Errorf("got[%d] = %v, want [%v]", i, got[i], want)
			}
		}
	})

	t.Run("chunks over batch limit of 128", func(t *testing.T) {
		var calls atomic.Int32
		var sizes []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			var req struct {
				Input []string `json:"input"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			sizes = append(sizes, len(req.Input))
			data := make([]openaiEmbedData, len(req.Input))
			for i, s := range req.Input {
				var idx int
				_, _ = fmt.Sscanf(s, "t-%d", &idx)
				data[i] = openaiEmbedData{Index: i, Embedding: []float32{float32(idx)}}
			}
			_ = json.NewEncoder(w).Encode(openaiEmbedResponse{Data: data})
		}))
		defer srv.Close()

		e, err := NewOpenAIEmbedder(OpenAIEmbedConfig{APIKey: "test-key", Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		e.embedURL = srv.URL + "/v1/embeddings"

		texts := make([]string, 135)
		for i := range texts {
			texts[i] = fmt.Sprintf("t-%d", i)
		}
		got, err := e.EmbedBatch(texts)
		if err != nil {
			t.Fatalf("EmbedBatch: %v", err)
		}
		if calls.Load() != 2 || len(sizes) != 2 || sizes[0] != 128 || sizes[1] != 7 {
			t.Fatalf("calls=%d sizes=%v, want 2 calls [128 7]", calls.Load(), sizes)
		}
		for i := range texts {
			if got[i][0] != float32(i) {
				t.Fatalf("got[%d] = %v, want [%d]", i, got[i], i)
			}
		}
	})

	t.Run("count mismatch and bad index return error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(openaiEmbedResponse{
				Data: []openaiEmbedData{{Index: 0, Embedding: []float32{1}}},
			})
		}))
		defer srv.Close()

		e, _ := NewOpenAIEmbedder(OpenAIEmbedConfig{APIKey: "k", Timeout: 5 * time.Second})
		e.embedURL = srv.URL
		if _, err := e.EmbedBatch([]string{"a", "b"}); err == nil || !strings.Contains(err.Error(), "count mismatch") {
			t.Fatalf("want count mismatch error, got %v", err)
		}
	})
}

func TestGeminiEmbedder_EmbedBatch(t *testing.T) {
	t.Run("single HTTP request to batchEmbedContents", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			wantPath := "/models/text-embedding-004:batchEmbedContents"
			if r.URL.Path != wantPath {
				t.Errorf("path = %q, want %q", r.URL.Path, wantPath)
			}
			if r.URL.Query().Get("key") != "gem-key" {
				t.Errorf("key query = %q, want gem-key", r.URL.Query().Get("key"))
			}
			var req geminiBatchEmbedRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode: %v", err)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			embs := make([]geminiEmbedValues, len(req.Requests))
			for i, item := range req.Requests {
				if item.Model != "models/text-embedding-004" {
					t.Errorf("request[%d].model = %q", i, item.Model)
				}
				embs[i] = geminiEmbedValues{Values: []float32{float32(i + 1), float32(len(item.Content.Parts[0].Text))}}
			}
			_ = json.NewEncoder(w).Encode(geminiBatchEmbedResponse{Embeddings: embs})
		}))
		defer srv.Close()

		e, err := NewGeminiEmbedder(GeminiEmbedConfig{APIKey: "gem-key", Model: "text-embedding-004", Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		e.baseURL = srv.URL

		if empty, err := e.EmbedBatch(nil); err != nil || len(empty) != 0 || calls.Load() != 0 {
			t.Fatalf("empty batch: got %v, %v, calls=%d", empty, err, calls.Load())
		}

		texts := []string{"first", "second", "third"}
		got, err := e.EmbedBatch(texts)
		if err != nil {
			t.Fatalf("EmbedBatch: %v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("got %d HTTP calls, want 1", calls.Load())
		}
		for i, s := range texts {
			if got[i][0] != float32(i+1) || got[i][1] != float32(len(s)) {
				t.Errorf("got[%d] = %v, want [%v %v]", i, got[i], i+1, len(s))
			}
		}
	})

	t.Run("chunks over batch limit of 100", func(t *testing.T) {
		var calls atomic.Int32
		var sizes []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			var req geminiBatchEmbedRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			sizes = append(sizes, len(req.Requests))
			embs := make([]geminiEmbedValues, len(req.Requests))
			for i, item := range req.Requests {
				var idx int
				_, _ = fmt.Sscanf(item.Content.Parts[0].Text, "g-%d", &idx)
				embs[i] = geminiEmbedValues{Values: []float32{float32(idx)}}
			}
			_ = json.NewEncoder(w).Encode(geminiBatchEmbedResponse{Embeddings: embs})
		}))
		defer srv.Close()

		e, err := NewGeminiEmbedder(GeminiEmbedConfig{APIKey: "gem-key", Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		e.baseURL = srv.URL

		texts := make([]string, 105)
		for i := range texts {
			texts[i] = fmt.Sprintf("g-%d", i)
		}
		got, err := e.EmbedBatch(texts)
		if err != nil {
			t.Fatalf("EmbedBatch: %v", err)
		}
		if calls.Load() != 2 || len(sizes) != 2 || sizes[0] != 100 || sizes[1] != 5 {
			t.Fatalf("calls=%d sizes=%v, want 2 calls [100 5]", calls.Load(), sizes)
		}
		for i := range texts {
			if got[i][0] != float32(i) {
				t.Fatalf("got[%d] = %v, want [%d]", i, got[i], i)
			}
		}
	})

	t.Run("count mismatch returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(geminiBatchEmbedResponse{
				Embeddings: []geminiEmbedValues{{Values: []float32{1}}},
			})
		}))
		defer srv.Close()

		e, _ := NewGeminiEmbedder(GeminiEmbedConfig{APIKey: "k", Timeout: 5 * time.Second})
		e.baseURL = srv.URL
		if _, err := e.EmbedBatch([]string{"a", "b"}); err == nil || !strings.Contains(err.Error(), "count mismatch") {
			t.Fatalf("want count mismatch error, got %v", err)
		}
	})
}

func TestRuntimeEmbedder_EmbedBatch_ClassifiesOllamaError(t *testing.T) {
	t.Setenv(config.EnvRigLease, "")
	t.Setenv(config.EnvOllamaHost, "")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer srv.Close()

	e, err := NewRuntimeEmbedder(EmbedConfig{
		Provider: "ollama",
		Ollama:   OllamaConfig{Model: "embeddinggemma", Endpoint: srv.URL, Timeout: 5 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.EmbedBatch([]string{"a", "b"})
	var providerErr *ai.ProviderError
	if !errors.As(err, &providerErr) || providerErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("want ProviderError 429, got %T %v", err, err)
	}
}
