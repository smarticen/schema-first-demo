package biz

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"example.com/wiki/internal/domain"
	queries "example.com/wiki/internal/queries"
	"example.com/wiki/internal/workers"
	"golang.org/x/sync/singleflight"
)

// The optional encoder catches up from committed search epochs on startup
// and retries failed batches without blocking a source revision.
type indexWorker struct {
	work    *Workspace
	encoder *encoder
	seen    map[string]string
	failed  bool
	fill    singleflight.Group
}

func (work *Workspace) registerIndex(rt *workers.Runtime) {
	provider := deploymentEncoder()
	if provider == nil {
		return
	}
	w := &indexWorker{work: work, encoder: provider, seen: make(map[string]string)}
	work.indexer = w
	rt.Add(domain.NewEmbeddingIndexPoller(w.pending, w.encode, w.accept, w.report))
}

func (w *indexWorker) pending(ctx context.Context) ([]queries.SearchEpoch, error) {
	spaces, err := w.work.store.Q(ctx).IndexSpaces(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(spaces, func(space queries.SearchEpoch) bool {
		return w.seen[space.SpaceID] == space.Token
	}), nil
}

func (w *indexWorker) encode(ctx context.Context, cut queries.SearchEpoch) (queries.SearchEpoch, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*w.encoder.batchTimeout)
	defer cancel()
	// The poller's drain must include the fill itself, even after cancellation.
	_, err, _ := w.fill.Do(w.work.fillTask(ctx, cut.SpaceID, w.encoder, 0))
	return cut, err
}

// A vector write advances the epoch. Remember the input token so the next
// scan still catches pending chunks beyond the per-space batch limit.
func (w *indexWorker) accept(cut queries.SearchEpoch) {
	w.seen[cut.SpaceID] = cut.Token
}

func (w *indexWorker) report(err error) {
	if err != nil && !w.failed {
		slog.Warn("embedding update delayed, retrying")
	}
	w.failed = err != nil
}

// A foreground query and the background encoder may race to catch up the
// same space. Coalesce them and never cache the user query or image.
func (work *Workspace) fillTask(ctx context.Context, space string, e *encoder, dim int) (string, func() (any, error)) {
	return space + ":" + e.model, func() (count any, err error) {
		// DoChan re-panics outside the poller's recovery boundary.
		defer func() {
			if recover() != nil {
				count, err = 0, errors.New("embedding fill panicked")
			}
		}()
		return work.fillEmbeddings(ctx, space, e, 32, dim)
	}
}

func (work *Workspace) populate(ctx context.Context, space string, e *encoder, dim int) (int, error) {
	if work.indexer == nil {
		return work.fillEmbeddings(ctx, space, e, 32, dim)
	}
	ready := work.indexer.fill.DoChan(work.fillTask(ctx, space, e, dim))
	// The shared job may have been started by another request or by a
	// longer-lived background worker. Respect this caller's own deadline.
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case result := <-ready:
		return result.Val.(int), result.Err
	}
}
