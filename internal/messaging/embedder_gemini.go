package messaging

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// GeminiEmbedder implements Embedder using the Gemini Embedding API.
type GeminiEmbedder struct {
	apiKey    string
	model     string
	dimension int
	timeout   time.Duration
	client    *http.Client
	baseURL   string // defaults to https://generativelanguage.googleapis.com/v1beta when empty
}

// NewGeminiEmbedder creates a new Gemini-based embedder.
func NewGeminiEmbedder(cfg GeminiEmbedConfig) (*GeminiEmbedder, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("Gemini API key is required")
	}

	model := cfg.Model
	if model == "" {
		model = "text-embedding-004"
	}

	dimension := cfg.Dimension
	if dimension == 0 {
		dimension = detectGeminiDimension(model)
	}

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &GeminiEmbedder{
		apiKey:    cfg.APIKey,
		model:     model,
		dimension: dimension,
		timeout:   timeout,
		client:    &http.Client{Timeout: timeout},
	}, nil
}

func detectGeminiDimension(_ string) int {
	return 768
}

type geminiEmbedRequest struct {
	Model   string             `json:"model"`
	Content geminiEmbedContent `json:"content"`
}

type geminiEmbedContent struct {
	Parts []geminiEmbedPart `json:"parts"`
}

type geminiEmbedPart struct {
	Text string `json:"text"`
}

type geminiEmbedResponse struct {
	Embedding *geminiEmbedValues `json:"embedding"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

type geminiEmbedValues struct {
	Values []float32 `json:"values"`
}

type geminiBatchEmbedRequest struct {
	Requests []geminiEmbedRequest `json:"requests"`
}

type geminiBatchEmbedResponse struct {
	Embeddings []geminiEmbedValues `json:"embeddings"`
	Error      *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

// Embed generates an embedding for a single text.
// For long texts, it chunks and averages the embeddings.
func (e *GeminiEmbedder) Embed(text string) ([]float32, error) {
	if len(text) <= MaxChunkSize {
		return e.embedSingle(text)
	}

	chunks := chunkText(text, MaxChunkSize)
	if len(chunks) == 0 {
		return nil, fmt.Errorf("no chunks generated from text")
	}

	var embeddings [][]float32
	for _, chunk := range chunks {
		emb, err := e.embedSingle(chunk)
		if err != nil {
			continue
		}
		embeddings = append(embeddings, emb)
	}

	if len(embeddings) == 0 {
		return nil, fmt.Errorf("all chunks failed to embed")
	}

	return averageEmbeddings(embeddings), nil
}

func (e *GeminiEmbedder) embedSingle(text string) ([]float32, error) {
	reqBody := geminiEmbedRequest{
		Model: "models/" + e.model,
		Content: geminiEmbedContent{
			Parts: []geminiEmbedPart{{Text: text}},
		},
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	base := e.baseURL
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	url := fmt.Sprintf("%s/models/%s:embedContent?key=%s", base, e.model, e.apiKey)

	ctx, cancel := context.WithTimeout(context.Background(), e.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini embed request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, embedHTTPError{provider: "gemini", status: resp.StatusCode, body: string(respBody)}
	}

	var embedResp geminiEmbedResponse
	if err := json.Unmarshal(respBody, &embedResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if embedResp.Error != nil {
		return nil, fmt.Errorf("gemini embed error: %s", embedResp.Error.Message)
	}

	if embedResp.Embedding == nil || len(embedResp.Embedding.Values) == 0 {
		return nil, fmt.Errorf("no embedding values returned")
	}

	return embedResp.Embedding.Values, nil
}

const geminiEmbedBatchSize = 100

func (e *GeminiEmbedder) embedBatchChunk(batch []string) ([][]float32, error) {
	reqs := make([]geminiEmbedRequest, len(batch))
	modelName := "models/" + e.model
	for i, text := range batch {
		reqs[i] = geminiEmbedRequest{
			Model: modelName,
			Content: geminiEmbedContent{
				Parts: []geminiEmbedPart{{Text: text}},
			},
		}
	}

	body, err := json.Marshal(geminiBatchEmbedRequest{Requests: reqs})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	base := e.baseURL
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	url := fmt.Sprintf("%s/models/%s:batchEmbedContents?key=%s", base, e.model, e.apiKey)

	ctx, cancel := context.WithTimeout(context.Background(), e.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini embed batch request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, embedHTTPError{provider: "gemini", status: resp.StatusCode, body: string(respBody)}
	}

	var embedResp geminiBatchEmbedResponse
	if err := json.Unmarshal(respBody, &embedResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if embedResp.Error != nil {
		return nil, fmt.Errorf("gemini embed error: %s", embedResp.Error.Message)
	}

	if len(embedResp.Embeddings) != len(batch) {
		return nil, fmt.Errorf("gemini embed batch count mismatch: got %d embeddings for %d inputs", len(embedResp.Embeddings), len(batch))
	}

	results := make([][]float32, len(batch))
	for i, emb := range embedResp.Embeddings {
		if len(emb.Values) == 0 {
			return nil, fmt.Errorf("no embedding values returned for input %d", i)
		}
		results[i] = emb.Values
	}
	return results, nil
}

// EmbedBatch generates embeddings for multiple texts using batched :batchEmbedContents requests.
func (e *GeminiEmbedder) EmbedBatch(texts []string) ([][]float32, error) {
	return embedBatchWithChunking(texts, geminiEmbedBatchSize, e.embedBatchChunk)
}

// Dimension returns the embedding dimension.
func (e *GeminiEmbedder) Dimension() int {
	return e.dimension
}

// ModelName returns the model identifier.
func (e *GeminiEmbedder) ModelName() string {
	return "gemini:" + e.model
}
