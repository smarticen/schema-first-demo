package domain

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const embeddingRequestLimit = 64 << 20

// NewEmbeddingHandler takes a trusted LiteRT-LM /v1/embeddings endpoint. The caller owns
// deadlines and index versioning. Never include content or service errors in logs.
func NewEmbeddingHandler(client *http.Client, endpoint, model string) (EmbeddingHandler, error) {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		u.RawQuery != "" || u.ForceQuery || !strings.HasSuffix(u.EscapedPath(), "/v1/embeddings") ||
		model == "" || strings.TrimSpace(model) != model || len(model) > embeddingRequestLimit {
		return nil, errors.New("invalid embedding configuration")
	}
	if client == nil {
		client = http.DefaultClient
	}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return func(ctx context.Context, task EmbeddingTask, inputs []EmbeddingInput) ([][]float64, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		body, err := embeddingRequest(model, task, inputs)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, errors.New("invalid embedding request")
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("embedding service unavailable")
		}
		defer resp.Body.Close()
		const limit = 8 << 20
		if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
			return nil, errors.New("embedding service rejected request or exceeded response limit")
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil || len(raw) > limit {
			return nil, errors.New("cannot read bounded embedding response")
		}
		return embeddingVectors(raw, model, len(inputs))
	}, nil
}

func embeddingRequest(model string, task EmbeddingTask, inputs []EmbeddingInput) ([]byte, error) {
	invalid := errors.New("invalid embedding input")
	if task > EmbeddingSimilarity || len(inputs) == 0 || len(inputs) > EmbeddingBatchSize {
		return nil, invalid
	}
	remaining := embeddingRequestLimit - len(model)
	for _, in := range inputs {
		remaining -= len(in.Text)
		if remaining < 0 || len(in.Images) > 24 || (len(in.Images) == 0 && strings.TrimSpace(in.Text) == "") {
			return nil, invalid
		}
		for _, image := range in.Images {
			remaining -= len(image)
			payload, ok := strings.CutPrefix(image, "data:image/png;base64,")
			if remaining < 0 || !ok {
				return nil, invalid
			}
			b, err := base64.StdEncoding.Strict().DecodeString(payload)
			if err != nil {
				return nil, invalid
			}
			if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
				return nil, invalid
			}
		}
	}

	prefix := [...]string{"title: none | text: ", "task: search result | query: ", "task: sentence similarity | query: "}
	// LiteRT-LM /v1/embeddings: each inner list produces one joint
	// embedding. A flat list of parts would merge independent samples.
	batch := make([][]any, len(inputs))
	for i, in := range inputs {
		parts := []any{map[string]string{"type": "text", "text": prefix[task] + in.Text}}
		for _, image := range in.Images {
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": image}})
		}
		batch[i] = parts
	}
	body, err := json.Marshal(map[string]any{"model": model, "input": batch, "encoding_format": "float"})
	if err != nil || len(body) > embeddingRequestLimit {
		return nil, errors.New("embedding request too large")
	}
	return body, nil
}

func embeddingVectors(body []byte, model string, count int) ([][]float64, error) {
	invalid := errors.New("invalid embedding response")
	var out struct {
		Model string `json:"model"`
		Data  []struct {
			Index     *int            `json:"index"`
			Embedding json.RawMessage `json:"embedding"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &out) != nil || out.Model != model || len(out.Data) != count {
		return nil, invalid
	}
	vectors := make([][]float64, count)
	dimension := 0
	for _, row := range out.Data {
		if row.Index == nil || *row.Index < 0 || *row.Index >= count || vectors[*row.Index] != nil {
			return nil, invalid
		}
		i, raw := *row.Index, row.Embedding
		// encoding/json would silently convert null coordinates to zero.
		if bytes.Contains(raw, []byte("null")) || json.Unmarshal(raw, &vectors[i]) != nil ||
			(dimension != 0 && len(vectors[i]) != dimension) || !NormalizeEmbedding(vectors[i]) {
			return nil, invalid
		}
		dimension = len(vectors[i])
	}
	return vectors, nil
}

// The handler decides how to interpret text and image references. The
// effect never adds instructions, decodes images or fetches references.
type EmbeddingInput struct {
	Text   string
	Images []string
}

type EmbeddingTask uint8

const (
	EmbeddingDocument EmbeddingTask = iota
	EmbeddingQuery
	EmbeddingSimilarity
)

type EmbeddingHandler func(context.Context, EmbeddingTask, []EmbeddingInput) ([][]float64, error)

const EmbeddingBatchSize = 8

// EmbeddingLimits is passed by value. Both bounds must be positive.
// A handler may enforce tighter constraints of its own.
type EmbeddingLimits struct {
	BatchSize     int
	MaxDimensions int
}

func defaultEmbeddingLimits() EmbeddingLimits {
	return EmbeddingLimits{BatchSize: EmbeddingBatchSize, MaxDimensions: 4096}
}

func (limits EmbeddingLimits) validate() error {
	if limits.BatchSize <= 0 || limits.MaxDimensions <= 0 {
		return errors.New("embedding batch size and maximum dimensions must be positive")
	}
	return nil
}

// Embed invokes a handler once with explicit bounds, without modifying the inputs.
func (limits EmbeddingLimits) Embed(ctx context.Context, h EmbeddingHandler, task EmbeddingTask, items []EmbeddingInput) ([][]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if h == nil {
		return nil, ErrEffectUnavailable
	}
	if err := limits.validate(); err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > limits.BatchSize || task > EmbeddingSimilarity {
		return nil, errors.New("invalid embedding task or batch size")
	}
	vectors, err := h(ctx, task, items)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !limits.validBatch(vectors, len(items), 0) {
		return nil, errors.New("invalid embedding response")
	}
	return vectors, nil
}

// BatchEmbeddings keeps keys and other application-only metadata local. Only
// one chunk of derived inputs is live. The caller checks access in encode,
// and controls when the collected results can be committed.
func BatchEmbeddings[T any](ctx context.Context, items []T, prepare func(T) (EmbeddingInput, error),
	encode func([]EmbeddingInput) ([][]float64, error), collect func(T, []float64, int) error) error {
	return BatchEmbeddingsWithLimits(ctx, defaultEmbeddingLimits(), items, prepare, encode, collect)
}

// BatchEmbeddingsWithLimits uses the requested chunk size and checks for
// a consistent dimension across all chunks before collecting each one.
func BatchEmbeddingsWithLimits[T any](ctx context.Context, limits EmbeddingLimits, items []T, prepare func(T) (EmbeddingInput, error),
	encode func([]EmbeddingInput) ([][]float64, error), collect func(T, []float64, int) error) error {
	if err := limits.validate(); err != nil {
		return err
	}
	dimension := 0
	for chunk := range slices.Chunk(items, limits.BatchSize) {
		inputs := make([]EmbeddingInput, len(chunk))
		for i, item := range chunk {
			if err := ctx.Err(); err != nil {
				return err
			}
			input, err := prepare(item)
			if err != nil {
				return err
			}
			inputs[i] = input
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		vectors, err := encode(inputs)
		if err != nil {
			return err
		}
		if !limits.validBatch(vectors, len(inputs), dimension) {
			return errors.New("embedding batch does not match its inputs")
		}
		dimension = len(vectors[0])
		for i, item := range chunk {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := collect(item, vectors[i], len(inputs[i].Images)); err != nil {
				return err
			}
		}
	}
	return nil
}

func validEmbeddingBatch(vectors [][]float64, count, dimension int) bool {
	return defaultEmbeddingLimits().validBatch(vectors, count, dimension)
}

// Reject invalid coordinates before exposing any part of the batch to a caller.
func (limits EmbeddingLimits) validBatch(vectors [][]float64, count, dimension int) bool {
	if count == 0 || len(vectors) != count {
		return false
	}
	if dimension == 0 {
		dimension = len(vectors[0])
	}
	if dimension == 0 || dimension > limits.MaxDimensions {
		return false
	}
	for _, vector := range vectors {
		if len(vector) != dimension || limits.norm(vector) == 0 {
			return false
		}
	}
	return true
}

func (limits EmbeddingLimits) norm(v []float64) float64 {
	if len(v) == 0 || len(v) > limits.MaxDimensions {
		return 0
	}
	var squared float64
	for _, x := range v {
		if math.Abs(x) > 1e10 || math.IsNaN(x) {
			return 0
		}
		squared += x * x
	}
	if squared <= 1e-40 {
		return 0
	}
	return math.Sqrt(squared)
}

// NormalizeEmbedding normalizes in place before pooling or cosine scoring.
func NormalizeEmbedding(v []float64) bool {
	return defaultEmbeddingLimits().Normalize(v)
}

// Normalize leaves v untouched on invalid bounds or coordinates.
func (limits EmbeddingLimits) Normalize(v []float64) bool {
	if limits.validate() != nil {
		return false
	}
	norm := limits.norm(v)
	if norm == 0 {
		return false
	}
	for i := range v {
		v[i] /= norm
	}
	return true
}
