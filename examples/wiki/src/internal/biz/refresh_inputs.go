package biz

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	gen "example.com/wiki/internal/biz"
)

// Local sources are observed and committed before freezing definitions.
// Consequently new counterevidence stays visible even if the target fails
// schema or coverage checks. A transaction failure leaves its hold intact.
func (work *Workspace) syncLocal(ctx context.Context, space string, full bool, ids []string) ([]string, error) {
	sources, err := work.originals(ctx, space)
	if err != nil {
		return nil, err
	}
	var failed, notes []string
	for _, src := range sources {
		if isRoot(src) || storedDocument(src) || src.Config["paused"] == "true" {
			continue
		}
		id := src.ID.String()
		if _, _, e := work.Sync(ctx, id, forceSync(full, ids, id)); e != nil {
			failed = append(failed, id)
			notes = append(notes, fmt.Sprintf("%s · %s", src.Name, e))
		}
	}
	if len(failed) > 0 {
		return failed, invalid(strings.Join(notes, "，"))
	}
	return nil, nil
}

func (work *Workspace) finishInput(ctx context.Context, s Snapshot) error {
	var held bool
	if err := work.store.One(ctx, gen.QueryInputObligations, s.Space, s.ID).Scan(&held); err != nil {
		return err
	}
	if !held {
		return nil
	}
	return work.store.Write(ctx, gen.QueryFinishInput, s.Space, s.ID)
}

func (work *Workspace) hasCopies(ctx context.Context, space string) (bool, error) {
	var found bool
	err := work.store.One(ctx, gen.QueryHasCopies, space).Scan(&found)
	return found, err
}

func (p *publicationPlan) clean() bool {
	return p.first == nil && !p.inventory.hasUnverified() && len(p.strategies) == 0 && p.inputs == p.publishedInput && len(p.issues) == 0 &&
		len(p.inventory.held) == 0 && len(p.inventory.prior.Pending) == 0 && len(p.inventory.prior.Deferred) == 0
}

func (work *Workspace) mustRetry(ctx context.Context, run *Run) (bool, error) {
	recent, err := work.store.History(ctx, run.Space, 2)
	if err != nil {
		return true, err
	}
	for _, previous := range recent {
		if previous.ID != run.ID && previous.State != "succeeded" {
			return true, nil
		}
	}
	missing := false
	err = each(ctx, work.store, gen.QueryUnindexedCurrent, func(*sql.Rows) error { missing = true; return nil }, run.Space)
	return missing, err
}
