package biz

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"example.com/wiki/app/internal/pgindex"
	gen "example.com/wiki/internal/biz"
)

// Both lanes are optional Kratos lifecycle workers. They read committed
// epochs, including on restart. Failure of an external service never rolls
// back a source revision and never blocks the other lane.
type indexWorker struct {
	work    *Workspace
	pg      *pgindex.Index
	usePG   bool
	encoder *encoder
	done    chan struct{}
	cancel  context.CancelFunc
	fill    singleflight.Group
}

func (work *Workspace) registerIndex(rt *gen.ArchRuntime) {
	dsn := strings.TrimSpace(os.Getenv("WIKI_PG_DSN"))
	provider := deploymentEncoder()
	if dsn == "" && provider == nil {
		return
	}
	w := &indexWorker{work: work, encoder: provider, usePG: dsn != "", done: make(chan struct{})}
	if w.usePG {
		var err error
		w.pg, err = pgindex.Open(context.Background(), dsn)
		if err != nil {
			slog.Warn("PostgreSQL search configuration invalid, using local retrieval")
		}
	}
	work.indexer = w
	rt.Add(w)
}

func (w *indexWorker) model() string {
	if w.encoder != nil {
		return w.encoder.model
	}
	return ""
}

func (w *indexWorker) Launch(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	w.cancel = cancel
	go func() {
		defer close(w.done)
		var lanes sync.WaitGroup
		if w.pg != nil {
			defer w.pg.Close()
			lanes.Go(func() { w.follow(ctx, "postgresql", w.mirror) })
		}
		if w.encoder != nil {
			lanes.Go(func() { w.follow(ctx, "encoder", w.encode) })
		}
		lanes.Wait()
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

type indexLane func(context.Context, pgindex.Cut) error

func (w *indexWorker) follow(ctx context.Context, name string, lane indexLane) {
	seen := map[string]string{}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	failed := false
	for {
		err := w.advance(ctx, seen, lane)
		if ctx.Err() != nil {
			return
		}
		if err != nil && !failed {
			slog.Warn("search projection delayed, retrying", "lane", name)
		}
		failed = err != nil
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *indexWorker) advance(ctx context.Context, seen map[string]string, lane indexLane) error {
	var queue []pgindex.Cut
	err := each(ctx, w.work.store, gen.QueryIndexSpaces, func(rows *sql.Rows) error {
		cut := pgindex.Cut{Model: w.model()}
		if err := rows.Scan(&cut.Space, &cut.Snapshot); err != nil {
			return err
		}
		if seen[cut.Space] != cut.Snapshot {
			queue = append(queue, cut)
		}
		return nil
	})
	if err != nil {
		return err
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
			err := lane(ctx, cut)
			done[i] = err == nil
			return err
		})
	}
	err = group.Wait()
	for i, ok := range done {
		if ok {
			seen[queue[i].Space] = queue[i].Snapshot
		}
	}
	return err
}

func (w *indexWorker) mirror(ctx context.Context, cut pgindex.Cut) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return w.pg.Sync(ctx, cut, projectionSource{w.work.store})
}

func (w *indexWorker) encode(ctx context.Context, cut pgindex.Cut) error {
	ctx, cancel := context.WithTimeout(ctx, 2*w.encoder.batchTimeout)
	defer cancel()
	_, err := w.work.populate(ctx, cut.Space, w.encoder, 0)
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
