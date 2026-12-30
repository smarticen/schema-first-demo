package biz

import (
	"context"
	"database/sql"

	gen "example.com/wiki/internal/biz"
)

// Latest can also be empty while a newer version is being parsed. That
// does not by itself remove access to the explicitly requested history.
func (work *Workspace) checkHistoricalAccess(ctx context.Context, doc Snapshot) error {
	if doc.Latest != "" {
		return nil
	}
	return work.checkSourceAccess(ctx, doc.Space, doc.ID)
}

func (work *Workspace) suspendedPages(ctx context.Context, space string) (map[string]bool, error) {
	ids := map[string]bool{}
	err := each(ctx, work.store, gen.QuerySuspendedPages, func(row *sql.Rows) error {
		var id string
		if err := row.Scan(&id); err != nil {
			return err
		}
		ids[id] = true
		return nil
	}, space)
	return ids, err
}

// A denied collection cannot prove that its documents were deleted.
// Retain the local identities, but suspend current and historical delivery
// until a complete authoritative traversal has rechecked this branch.
func (r *importRun) suspendBranch(ctx context.Context, parent string) error {
	return r.suspendBranches(ctx, []string{parent})
}

func (r *importRun) suspendMissing(ctx context.Context, confirmed map[string]bool) error {
	var keys []string
	for key := range r.docs {
		if !confirmed[key] {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	return r.suspendBranches(ctx, keys)
}

func (r *importRun) suspendBranches(ctx context.Context, parents []string) error {
	keys := r.branches(parents)
	return r.transaction(ctx, func(ctx context.Context) error {
		if err := r.revokeBranchGrants(ctx, keys); err != nil {
			return err
		}
		for _, key := range keys {
			task := obligation{source: r.id, document: key, attempt: "access:" + r.attempt, detail: "子树访问权限待核实"}
			if err := task.open(ctx, r.work.store, r.root.SpaceId); err != nil {
				return err
			}
			r.held = append(r.held, task)
		}
		return nil
	})
}

// Public grants to a copied document must not come back after the
// upstream branch becomes readable again.
func (r *importRun) revokeBranchGrants(ctx context.Context, keys []string) error {
	docs := make([]*gen.Source, 0, len(keys))
	for _, key := range keys {
		if item := r.docs[key]; item != nil {
			doc, err := r.owned(ctx, item)
			if err != nil {
				return err
			}
			docs = append(docs, doc)
		}
	}
	lost, err := r.work.lostSources(ctx, r.root.SpaceId, docs)
	if err != nil {
		return err
	}
	for id := range lost {
		if err = r.work.store.Write(ctx, gen.QueryClearShares, r.root.SpaceId, id); err != nil {
			return err
		}
		// Directory cards read a stored summary. An empty replacement
		// cursor marks all observations pending, including older ones.
		if err = r.work.store.Write(ctx, gen.QueryMarkOutdated, r.root.SpaceId, id, id, ""); err != nil {
			return err
		}
	}
	return nil
}

func (r *importRun) branches(keys []string) []string {
	children := map[string][]string{}
	for key, item := range r.docs {
		children[item.Container] = append(children[item.Container], key)
	}
	seen := map[string]bool{}
	for _, key := range keys {
		seen[key] = true
	}
	for i := 0; i < len(keys); i++ {
		for _, child := range children[keys[i]] {
			if !seen[child] {
				seen[child] = true
				keys = append(keys, child)
			}
		}
	}
	return keys
}
