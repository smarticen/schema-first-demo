package biz

import (
	"context"

	source "example.com/wiki/internal/domain/contracts/source"
	ops "example.com/wiki/internal/operations"
	"github.com/samber/lo"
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
	return querySet(work.store.Q(ctx).SuspendedPages(ctx, space))
}

// A denied collection cannot prove that its documents were deleted.
// Retain the local identities, but suspend current and historical delivery
// until a complete authoritative traversal has rechecked this branch.
func (r *importRun) suspendMissing(ctx context.Context, confirmed map[string]bool) error {
	keys := lo.FilterKeys(r.docs, func(key string, _ *source.ConnectorItem) bool { return !confirmed[key] })
	return r.suspendBranches(ctx, keys)
}

func (r *importRun) suspendBranches(ctx context.Context, parents []string) error {
	if len(parents) == 0 {
		return nil
	}
	keys := r.branches(parents)
	return r.transaction(ctx, func(ctx context.Context) error {
		if err := r.revokeBranchGrants(ctx, keys); err != nil {
			return err
		}
		for _, key := range keys {
			task := obligation{SourceID: r.id, DocumentID: key, Attempt: "access:" + r.attempt, Detail: "子树访问权限待核实"}
			if err := openObligation(ctx, r.work.store, r.root.SpaceId, task); err != nil {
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
	docs, err := r.ownedDocuments(ctx, keys)
	if err != nil {
		return err
	}
	lost, err := r.work.lostSources(ctx, r.root.SpaceId, docs)
	if err != nil {
		return err
	}
	for id := range lost {
		if err = ops.SpaceID(r.root.SpaceId).ClearShares(ctx, r.work.store.Q(ctx), id); err != nil {
			return err
		}
		// Directory cards read a stored summary. An empty replacement
		// cursor marks all observations pending, including older ones.
		if err = ops.SpaceID(r.root.SpaceId).SourceID(id).MarkOutdated(ctx, r.work.store.Q(ctx), ""); err != nil {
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
	return expandComponent(keys, children, map[string]bool{})
}
