package builtins

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/pkg/ai"
	"github.com/sunholo-data/ailang/pkg/ai/ollama/wire"
)

// Ollama embedding builtin for AILANG
// Part of DX-18 (Neural Embeddings via Ollama)

func init() {
	registerOllamaEmbed()
	registerOllamaEmbedMedia()
	registerOllamaEmbedResult()
	registerOllamaEmbedMediaResult()
}

// registerOllamaEmbed registers the _ollama_embed builtin
func registerOllamaEmbed() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai",
		Name:    "_ollama_embed",
		NumArgs: 2,
		IsPure:  false, // Has IO effect (network call)
		Effect:  "IO",
		Type:    makeOllamaEmbedType,
		Impl:    ollamaEmbedImpl,

		Metadata: &BuiltinMetadata{
			Description: "Generate embeddings using Ollama",
			LongDesc:    "Calls Ollama's embedding API to generate vector embeddings for text. Requires Ollama to be running locally with an embedding model (e.g., embeddinggemma).",
			Params: []ParamDoc{
				{Name: "model", Description: "The Ollama model name (e.g., 'embeddinggemma')"},
				{Name: "text", Description: "The text to embed"},
			},
			Returns: "list[float]: The embedding vector",
			Examples: []Example{
				{Code: `_ollama_embed("embeddinggemma", "Hello world")`, Description: "Generate embedding for text"},
			},
			SeeAlso:   []string{"_ollama_embed_media", "_simhash", "_hamming_distance"},
			Since:     "v0.5.12",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "embedding", "ollama", "neural"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _ollama_embed: %v", err))
	}
}

// makeOllamaEmbedType builds the type signature for _ollama_embed
// Type: (string, string) -> list[float] ! {IO}
func makeOllamaEmbedType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(), // model
		T.String(), // text
	).Returns(T.List(T.Float())).Effects("IO")
}

// ollamaEmbedImpl is the implementation for _ollama_embed
func ollamaEmbedImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	modelVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed: expected String model, got %T", args[0])
	}

	textVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed: expected String text, got %T", args[1])
	}

	return ollamaEmbedRequest("_ollama_embed", modelVal.Value, textVal.Value, 30*time.Second)
}

// registerOllamaEmbedMedia registers the _ollama_embed_media builtin
func registerOllamaEmbedMedia() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/ai",
		Name:    "_ollama_embed_media",
		NumArgs: 4,
		IsPure:  false, // Has IO effect (network call)
		Effect:  "IO",
		Type:    makeOllamaEmbedMediaType,
		Impl:    ollamaEmbedMediaImpl,

		Metadata: &BuiltinMetadata{
			Description: "Generate a multimodal embedding (text, image, audio) using Ollama",
			LongDesc: "Calls Ollama's embedding API with a single input that may carry text, an image and audio together, " +
				"for models with the vision or audio capability (e.g., embeddinggemma-2, Ollama >= 0.36). " +
				"An empty string or empty bytes means that part is absent; at least one part must be present. " +
				"Image and audio are raw bytes (PNG/JPEG, WAV); the builtin base64-encodes them. " +
				"The vector shares the model's text space, so it compares directly with _ollama_embed output from the same model.",
			Params: []ParamDoc{
				{Name: "model", Description: "The Ollama model name (e.g., 'embeddinggemma-2')"},
				{Name: "text", Description: "Text to embed alongside the media, or \"\" for none"},
				{Name: "image", Description: "Image bytes, or empty bytes for none"},
				{Name: "audio", Description: "Audio bytes, or empty bytes for none"},
			},
			Returns: "list[float]: The embedding vector",
			Examples: []Example{
				{Code: `_ollama_embed_media("embeddinggemma-2", "", imgBytes, _bytes_from_string(""))`, Description: "Embed an image on its own"},
				{Code: `_ollama_embed_media("embeddinggemma-2", "a cat on a windowsill", imgBytes, _bytes_from_string(""))`, Description: "Embed an image together with a caption"},
			},
			SeeAlso:   []string{"_ollama_embed"},
			Since:     "v0.53.0",
			Stability: StabilityExperimental,
			Tags:      []string{"ai", "embedding", "ollama", "neural", "multimodal", "image", "audio"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _ollama_embed_media: %v", err))
	}
}

// makeOllamaEmbedMediaType builds the type signature for _ollama_embed_media
// Type: (string, string, bytes, bytes) -> list[float] ! {IO}
func makeOllamaEmbedMediaType() types.Type {
	T := types.NewBuilder()
	return T.Func(
		T.String(), // model
		T.String(), // text
		T.Bytes(),  // image
		T.Bytes(),  // audio
	).Returns(T.List(T.Float())).Effects("IO")
}

// ollamaEmbedMediaImpl is the implementation for _ollama_embed_media
func ollamaEmbedMediaImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	modelVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media: expected String model, got %T", args[0])
	}
	textVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media: expected String text, got %T", args[1])
	}
	imageVal, ok := args[2].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media: expected Bytes image, got %T", args[2])
	}
	audioVal, ok := args[3].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media: expected Bytes audio, got %T", args[3])
	}

	input := ollamaMediaInput(textVal.Value, imageVal.Value, audioVal.Value)
	if len(input) == 0 {
		return nil, fmt.Errorf("_ollama_embed_media: text, image and audio are all empty")
	}

	// Media inputs are larger and vision/audio models load slower than text-only ones
	return ollamaEmbedRequest("_ollama_embed_media", modelVal.Value, input, 120*time.Second)
}

// ollamaMediaInput builds Ollama's multimodal embed input object, omitting empty parts
func ollamaMediaInput(text string, image, audio []byte) map[string]string {
	input := map[string]string{}
	if text != "" {
		input["text"] = text
	}
	if len(image) > 0 {
		input["image"] = base64.StdEncoding.EncodeToString(image)
	}
	if len(audio) > 0 {
		input["audio"] = base64.StdEncoding.EncodeToString(audio)
	}
	return input
}

// ollamaEmbedRequest calls Ollama's embed API with one input and returns its vector
func ollamaEmbedRequest(name, model string, input any, timeout time.Duration) (eval.Value, error) {
	floats, err := ollamaEmbedFloats(name, model, input, timeout)
	if err != nil {
		return nil, err
	}
	return floatSliceToListValue(floats), nil
}

// ollamaEmbedFloats calls Ollama's embed API with one input and returns float64 values.
func ollamaEmbedFloats(name, model string, input any, timeout time.Duration) ([]float64, error) {
	client, err := wire.ClientFromEnvironment()
	if err != nil {
		return nil, fmt.Errorf("%s: failed to create Ollama client: %w", name, err)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	resp, err := client.Embed(goCtx, &wire.EmbedRequest{
		Model: model,
		Input: input,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: Ollama embed failed: %w", name, err)
	}

	if len(resp.Embeddings) == 0 {
		return nil, fmt.Errorf("%s: no embeddings returned", name)
	}

	embedding := resp.Embeddings[0]
	out := make([]float64, len(embedding))
	for i, v := range embedding {
		out[i] = float64(v)
	}
	return out, nil
}

func floatSliceToListValue(floats []float64) *eval.ListValue {
	elements := make([]eval.Value, len(floats))
	for i, v := range floats {
		elements[i] = &eval.FloatValue{Value: v}
	}
	return &eval.ListValue{Elements: elements}
}

func embedErrorRecordType(T *types.Builder) types.Type {
	return T.Record(
		types.Field("code", T.String()),
		types.Field("message", T.String()),
		types.Field("retryable", T.Bool()),
	)
}

func makeOkFloatsResult(floats []float64) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{floatSliceToListValue(floats)},
	}
}

func makeEmbedErrResult(e *ai.AIError) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields: []eval.Value{&eval.RecordValue{
			Fields: map[string]eval.Value{
				"code":      &eval.StringValue{Value: e.Code},
				"message":   &eval.StringValue{Value: e.Message},
				"retryable": &eval.BoolValue{Value: e.Retryable},
			},
		}},
	}
}

// classifyOllamaEmbedError classifies Ollama embed errors using ai.ClassifyError
// plus explicit handling for empty-embedding / malformed-JSON / missing-model cases (#1798).
func classifyOllamaEmbedError(err error) *ai.AIError {
	if err == nil {
		return ai.NewAIError(ai.CodeInternal, "nil error", false)
	}
	msg := err.Error()
	msgLower := strings.ToLower(msg)
	switch {
	case strings.Contains(msgLower, "no embeddings returned"),
		strings.Contains(msgLower, "invalid character"),
		strings.Contains(msgLower, "unexpected end of json"),
		strings.Contains(msgLower, "cannot unmarshal"):
		return ai.NewAIError(ai.CodeProtocolError, msg, false)
	case strings.Contains(msgLower, "try pulling it first"),
		strings.Contains(msgLower, "status 404"),
		strings.Contains(msgLower, "not found"):
		return ai.NewAIError(ai.CodeModelNotFound, msg, false)
	}
	return ai.ClassifyError(err)
}

func registerOllamaEmbedResult() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/embedding",
		Name:    "_ollama_embed_result",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "IO",
		Type:    makeOllamaEmbedResultType,
		Impl:    ollamaEmbedResultImpl,
		Metadata: &BuiltinMetadata{
			Description: "Generate text embeddings via Ollama, returning Result[[float], EmbedError]",
			LongDesc:    "Result-returning counterpart of _ollama_embed (#1798). Returns Err(EmbedError{code, message, retryable}) instead of crashing when Ollama is unavailable, times out, lacks the model, or returns empty embeddings.",
			Params: []ParamDoc{
				{Name: "model", Description: "The Ollama model name (e.g., 'embeddinggemma')"},
				{Name: "text", Description: "The text to embed"},
			},
			Returns:   "Result[[float], EmbedError]",
			SeeAlso:   []string{"_ollama_embed", "std/embedding.ollamaEmbedResult"},
			Since:     "v1.2.0",
			Stability: StabilityExperimental,
			Tags:      []string{"embedding", "ollama", "result", "typed-errors"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _ollama_embed_result: %v", err))
	}
}

func makeOllamaEmbedResultType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String()).
		Returns(T.App("Result", T.List(T.Float()), embedErrorRecordType(T))).
		Effects("IO")
}

func ollamaEmbedResultImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	modelVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_result: expected String model, got %T", args[0])
	}
	textVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_result: expected String text, got %T", args[1])
	}
	floats, err := ollamaEmbedFloats("_ollama_embed_result", modelVal.Value, textVal.Value, 30*time.Second)
	if err != nil {
		return makeEmbedErrResult(classifyOllamaEmbedError(err)), nil
	}
	return makeOkFloatsResult(floats), nil
}

func registerOllamaEmbedMediaResult() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/embedding",
		Name:    "_ollama_embed_media_result",
		NumArgs: 4,
		IsPure:  false,
		Effect:  "IO",
		Type:    makeOllamaEmbedMediaResultType,
		Impl:    ollamaEmbedMediaResultImpl,
		Metadata: &BuiltinMetadata{
			Description: "Generate a multimodal embedding via Ollama, returning Result[[float], EmbedError]",
			LongDesc:    "Result-returning counterpart of _ollama_embed_media (#1798). Returns Err(EmbedError{code, message, retryable}) on empty inputs, unavailable Ollama daemon, timeout, missing model, or empty embeddings.",
			Params: []ParamDoc{
				{Name: "model", Description: "The Ollama model name (e.g., 'embeddinggemma-2')"},
				{Name: "text", Description: "Text to embed alongside the media, or \"\" for none"},
				{Name: "image", Description: "Image bytes, or empty bytes for none"},
				{Name: "audio", Description: "Audio bytes, or empty bytes for none"},
			},
			Returns:   "Result[[float], EmbedError]",
			SeeAlso:   []string{"_ollama_embed_media", "std/embedding.ollamaEmbedMediaResult"},
			Since:     "v1.2.0",
			Stability: StabilityExperimental,
			Tags:      []string{"embedding", "ollama", "multimodal", "result", "typed-errors"},
			Category:  "ai",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _ollama_embed_media_result: %v", err))
	}
}

func makeOllamaEmbedMediaResultType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String(), T.Bytes(), T.Bytes()).
		Returns(T.App("Result", T.List(T.Float()), embedErrorRecordType(T))).
		Effects("IO")
}

func ollamaEmbedMediaResultImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	modelVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media_result: expected String model, got %T", args[0])
	}
	textVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media_result: expected String text, got %T", args[1])
	}
	imageVal, ok := args[2].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media_result: expected Bytes image, got %T", args[2])
	}
	audioVal, ok := args[3].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_ollama_embed_media_result: expected Bytes audio, got %T", args[3])
	}
	input := ollamaMediaInput(textVal.Value, imageVal.Value, audioVal.Value)
	if len(input) == 0 {
		return makeEmbedErrResult(ai.NewAIError(ai.CodeSchemaValidation, "_ollama_embed_media_result: text, image and audio are all empty", false)), nil
	}
	floats, err := ollamaEmbedFloats("_ollama_embed_media_result", modelVal.Value, input, 120*time.Second)
	if err != nil {
		return makeEmbedErrResult(classifyOllamaEmbedError(err)), nil
	}
	return makeOkFloatsResult(floats), nil
}
