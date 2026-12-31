package biz

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"example.com/wiki/internal/domain"
	queries "example.com/wiki/internal/queries"
)

// Stop inside the first transaction, before the encoder needs real data.
type fillStore struct {
	Store
	run func(context.Context) error
}

func (s fillStore) InTx(ctx context.Context, _ func(context.Context) error) error {
	return s.run(ctx)
}

func TestEmbeddingFillContainsPanics(t *testing.T) {
	work := &Workspace{store: fillStore{run: func(context.Context) error { panic("private data") }}}
	w := &indexWorker{work: work, encoder: &encoder{model: "local", batchTimeout: time.Minute}}
	work.indexer = w
	if count, err := work.populate(t.Context(), "docs", w.encoder, 2); count != 0 || err == nil || err.Error() != "embedding fill panicked" {
		t.Fatalf("foreground panic returned (%d, %v)", count, err)
	}
	if _, err := w.encode(t.Context(), queries.SearchEpoch{SpaceID: "docs"}); err == nil || err.Error() != "embedding fill panicked" {
		t.Fatalf("background panic returned %v", err)
	}
}

func TestEmbeddingPollerWaitsForFillCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, cleanup := make(chan struct{}), make(chan struct{})
		work := &Workspace{store: fillStore{run: func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			<-cleanup
			return ctx.Err()
		}}}
		w := &indexWorker{work: work, encoder: &encoder{model: "local", batchTimeout: time.Minute}}
		work.indexer = w
		poller := domain.NewEmbeddingIndexPoller(func(context.Context) ([]queries.SearchEpoch, error) {
			return []queries.SearchEpoch{{SpaceID: "docs"}}, nil
		}, w.encode, w.accept, w.report)
		poller.Launch(t.Context())
		<-started

		// A foreground waiter can leave without taking down the shared fill.
		ctx, cancel := context.WithCancel(t.Context())
		query := make(chan error, 1)
		go func() {
			_, err := work.populate(ctx, "docs", w.encoder, 2)
			query <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-query; !errors.Is(err, context.Canceled) {
			t.Errorf("foreground cancellation = %v", err)
		}

		done := make(chan error, 1)
		go func() { done <- poller.Shutdown(t.Context()) }()
		synctest.Wait()
		select {
		case err := <-done:
			close(cleanup)
			t.Fatalf("shutdown returned before fill cleanup: %v", err)
		default:
		}
		close(cleanup)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}
