package domain

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// Each resource supplies its typed operations on a use case with no repository.
// Invalid inputs must stop before any I/O and return that resource's own error.
func checkResourceGuards[T any](t *testing.T, invalid error,
	get func(context.Context, uuid.UUID) (*T, error),
	create, update func(context.Context, *T) (*T, error),
	remove func(context.Context, uuid.UUID) error,
) {
	t.Helper()
	ctx := t.Context()
	check := func(name string, item *T, err error) {
		t.Helper()
		if item != nil || !errors.Is(err, invalid) {
			t.Errorf("%s: got %v, %v, want nil, %v", name, item, err, invalid)
		}
	}
	item, err := get(ctx, uuid.Nil)
	check("get without id", item, err)
	item, err = create(ctx, nil)
	check("create nil", item, err)
	item, err = update(ctx, nil)
	check("update nil", item, err)
	item, err = update(ctx, new(T))
	check("update without id", item, err)
	check("delete without id", nil, remove(ctx, uuid.Nil))
}
