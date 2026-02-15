package gptease

import (
	"context"
	"fmt"

	openai "github.com/openai/openai-go/v3"
)

const DEFAULT_EMBEDDING_MODEL = openai.EmbeddingModelTextEmbedding3Large

type Embedding []float32

// Dot computes the dot product of two embeddings.
//
// When the vectors are normalized, the dot product is the cosine similarity.
// This is typically the case unless you've generated your own or done some
// arithmetic on them.
func (e Embedding) Dot(other Embedding) float32 {
	var sum float32
	for i, x := range e {
		sum += x * other[i]
	}
	return sum
}

// Embed computes a vector embedding of a text string.
//
// Aside from the embedding vector, it returns the number of tokens found in
// the text. This can be useful to know how large the text is in the eyes of
// the AI, for example when using the embedding for Retrieval Augmented
// Generation (RAG).
func Embed(text string) (v Embedding, tokenCount int, err error) {
	return Embedder{}.Embed(text)
}

type Embedder struct {
	Model      string
	Dimensions int
}

func (e Embedder) Embed(text string) (v Embedding, tokenCount int, err error) {
	client, err := DefaultClient()
	if err != nil {
		return nil, 0, err
	}
	var model = openai.EmbeddingModel(e.Model)
	if model == "" {
		model = DEFAULT_EMBEDDING_MODEL
	}

	params := openai.EmbeddingNewParams{
		Model: model,
		Input: openai.EmbeddingNewParamsInputUnion{
			OfArrayOfStrings: []string{text},
		},
	}
	if e.Dimensions > 0 {
		params.Dimensions = openai.Int(int64(e.Dimensions))
	}

	resp, err := client.Embeddings.New(context.Background(), params)
	if err != nil {
		return nil, 0, err
	}

	if len(resp.Data) == 0 {
		return nil, 0, fmt.Errorf("embedding response contained no data")
	}

	// Convert float64 slice to float32 slice
	embedding := make(Embedding, len(resp.Data[0].Embedding))
	for i, v := range resp.Data[0].Embedding {
		embedding[i] = float32(v)
	}

	return embedding, int(resp.Usage.PromptTokens), nil
}
