package domain

import (
	"errors"
	"testing"
)

func TestCompilerEffectsRequireHandlers(t *testing.T) {
	var effects CompilerEffects
	if err := effects.RecordAudit(t.Context(), nil); !errors.Is(err, ErrEffectUnavailable) {
		t.Fatal(err)
	}
}

func TestRetrievalEffectsRequireHandlers(t *testing.T) {
	var effects RetrievalEffects
	if _, err := effects.Embed(t.Context(), EmbeddingQuery, nil); !errors.Is(err, ErrEffectUnavailable) {
		t.Fatal(err)
	}
}
