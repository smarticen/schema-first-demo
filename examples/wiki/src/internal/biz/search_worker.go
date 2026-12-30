package biz

import (
	"context"
	"log/slog"
	"time"

	queries "example.com/wiki/internal/queries"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	gen "example.com/wiki/internal/biz"
)

// The optional encoder catches up from committed search epochs on startup
// and retries failed batches without blocking a source revision.
type indexWorker struct {
	work    *Workspace
	encoder *encoder
	done    chan struct{}
	cancel  context.CancelFunc
	fill    singleflight.Group
}

func (work *Workspace) registerIndex(rt *gen.ArchRuntime) {
	provider := deploymentEncoder()
	if provider == nil {
		return
	}
	work.indexer = &indexWorker{work: work, encoder: provider, done: make(chan struct{})}
	rt.Add(work.indexer)
}

func (w *indexWorker) Launch(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	w.cancel = cancel
	go func() {
		defer close(w.done)
		w.follow(ctx)
	}()
}

func (w *indexWorker) Shutdown(ctx context.Context) error {
	w.cancel()
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *indexWorker) follow(ctx context.Context) {
	seen := map[string]string{}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	failed := false
	for {
		err := w.advance(ctx, seen)
		if ctx.Err() != nil {
			return
		}
		if err != nil && !failed {
			slog.Warn("embedding update delayed, retrying")
		}
		failed = err != nil
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *indexWorker) advance(ctx context.Context, seen map[string]string) error {
	spaces, err := w.work.store.Q(ctx).IndexSpaces(ctx)
	if err != nil {
		return err
	}
	var queue []queries.SearchEpoch
	for _, space := range spaces {
		if seen[space.SpaceID] != space.Token {
			queue = append(queue, space)
		}
	}
	// One slow space must not stall the next space. Both the number of
	// active encodes and database connections remain bounded.
	var group errgroup.Group
	group.SetLimit(2)
	done := make([]bool, len(queue))
	for i, cut := range queue {
		if ctx.Err() != nil {
			break
		}
		group.Go(func() error {
			err := w.encode(ctx, cut.SpaceID)
			done[i] = err == nil
			return err
		})
	}
	err = group.Wait()
	for i, ok := range done {
		if ok {
			seen[queue[i].SpaceID] = queue[i].Token
		}
	}
	return err
}

func (w *indexWorker) encode(ctx context.Context, space string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*w.encoder.batchTimeout)
	defer cancel()
	_, err := w.work.populate(ctx, space, w.encoder, 0)
	return err
}

// A foreground query and the background encoder may race to catch up the
// same space. Coalesce them and never cache the user query or image.
func (work *Workspace) populate(ctx context.Context, space string, e *encoder, dim int) (int, error) {
	if work.indexer == nil {
		return work.fillEmbeddings(ctx, space, e, 32, dim)
	}
	ready := work.indexer.fill.DoChan(space+":"+e.model, func() (any, error) {
		return work.fillEmbeddings(ctx, space, e, 32, dim)
	})
	// The shared job may have been started by another request or by a
	// longer-lived background worker. Respect this caller's own deadline.
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case result := <-ready:
		return result.Val.(int), result.Err
	}
}
