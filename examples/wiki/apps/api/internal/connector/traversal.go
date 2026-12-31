package connector

import (
	"context"
	"errors"
	"slices"
)

type traversal struct {
	known       map[string]string
	emit        Sink
	seen        map[string]bool
	limit       int
	blocked     map[string]bool
	attachments map[string][]string
}

func (t traversal) add(id string) error {
	if id == "" || t.seen[id] || len(t.seen) >= t.limit {
		return ErrIncomplete
	}
	t.seen[id] = true
	return nil
}

// Denial of a continuation does not establish that the entire root
// disappeared. Suspend only what the provider has not confirmed.
func (t traversal) inventoryError(err error) error {
	if !errors.Is(err, ErrLost) || len(t.seen) == 0 {
		return err
	}
	if t.emit.SuspendMissing != nil {
		if err = t.emit.SuspendMissing(t.seen); err != nil {
			return err
		}
	}
	return ErrIncomplete
}

func (c *client) traversal(known map[string]string, emit Sink) traversal {
	return traversal{known: known, emit: emit, limit: c.limit, seen: map[string]bool{}, blocked: map[string]bool{}}
}

func (t traversal) complete(err error) error {
	if err == nil && len(t.blocked) != 0 {
		return ErrIncomplete
	}
	return err
}

func (t traversal) suspend(parent string) error {
	if t.blocked[parent] {
		return nil
	}
	t.blocked[parent] = true
	if t.emit.Suspend != nil {
		return t.emit.Suspend(parent)
	}
	return nil
}

// Both numeric offsets and opaque tokens must advance. Commit the current
// page before inspecting its continuation, even when the next cursor is bad.
// Providers enforce their own item budgets when loading or visiting rows.
func paginate[T any, K comparable](ctx context.Context, load func(K) ([]T, K, bool, error), accept func([]T) error) error {
	seen := map[K]bool{}
	var cursor K
	for !seen[cursor] {
		if err := ctx.Err(); err != nil {
			return err
		}
		seen[cursor] = true
		rows, next, more, err := load(cursor)
		if err != nil {
			return err
		}
		if rows == nil {
			return ErrIncomplete
		}
		if err = accept(rows); err != nil {
			return err
		}
		if !more {
			return nil
		}
		if len(rows) == 0 {
			return ErrIncomplete
		}
		cursor = next
	}
	return ErrIncomplete
}

// Validate and checkpoint metadata for a complete page before downloading.
// Only individual visits can count the record towards confirmed inventory.
func visitPage[T any](ctx context.Context, t traversal, rows []T, describe func(T) Item, visit func(T, Item) error) error {
	items := make([]Item, len(rows))
	for i, row := range rows {
		items[i] = describe(row)
		if items[i].Key == "" {
			return ErrIncomplete
		}
	}
	if t.emit.ObservePage != nil {
		// Observers may retain or reorder the supplied slice. Keep the
		// association between each provider row and its validated metadata.
		observed := slices.Clone(items)
		for i := range observed {
			observed[i].Body = slices.Clone(observed[i].Body)
		}
		if err := t.emit.ObservePage(observed); err != nil {
			return err
		}
	}
	for i, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := visit(row, items[i]); err != nil {
			return err
		}
	}
	return nil
}
