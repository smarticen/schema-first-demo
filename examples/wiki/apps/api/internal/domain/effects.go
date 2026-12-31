package domain

import (
	"context"
	"errors"
	"time"
)

var ErrEffectUnavailable = errors.New("effect handler unavailable")

func (h EmbeddingHandler) Embed(ctx context.Context, task EmbeddingTask, items []EmbeddingInput) ([][]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if h == nil {
		return nil, ErrEffectUnavailable
	}
	if len(items) == 0 || len(items) > EmbeddingBatchSize || task > EmbeddingSimilarity {
		return nil, errors.New("invalid embedding task or batch size")
	}
	vectors, err := h(ctx, task, items)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validEmbeddingBatch(vectors, len(items), 0) {
		return nil, errors.New("invalid embedding response")
	}
	return vectors, nil
}

// CompilerEffects exposes only the handlers requested by this component.
type CompilerEffects struct {
	RecordAuditHandler func(context.Context, *AuditCommand) error
}

// RecordAudit submits one command to the local writer. The writer acknowledges completion.
func (e CompilerEffects) RecordAudit(ctx context.Context, in *AuditCommand) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.RecordAuditHandler == nil {
		return ErrEffectUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5000*time.Millisecond)
	defer cancel()
	if in == nil {
		return errors.New("nil audit command")
	}
	if err := e.RecordAuditHandler(ctx, in); err != nil {
		return err
	}
	return ctx.Err()
}

// RetrievalEffects exposes only the handlers requested by this component.
type RetrievalEffects struct {
	EmbeddingHandler
}
