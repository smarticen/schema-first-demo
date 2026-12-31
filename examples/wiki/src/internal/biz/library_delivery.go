package biz

import (
	"context"
	"slices"

	"github.com/samber/lo"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func (work *Workspace) suspendedLibrary(ctx context.Context, space string) (map[string]bool, error) {
	return querySet(work.store.Q(ctx).SuspendedLibraryItems(ctx, space))
}

// Both listing and delivery call this inside a transaction. Directory
// maintenance uses unfiltered Items so hidden children still count.
func (work *Workspace) readableItems(ctx context.Context, space string) ([]LibraryItem, error) {
	items, err := work.store.Items(ctx, space)
	if err != nil {
		return nil, err
	}
	blocked, err := work.suspendedLibrary(ctx, space)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(item LibraryItem) bool { return blocked[item.ID] }), nil
}

func (work *Workspace) visibleLibrary(ctx context.Context, space string) ([]LibraryItem, error) {
	var visible []LibraryItem
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		var err error
		visible, err = work.readableItems(ctx, space)
		return err
	})
	if g, _ := ctx.Value(grantKey{}).(grant); err == nil && g.library != nil {
		for _, item := range visible {
			g.library[item.ID] = true
		}
	}
	return discardOnError(visible, err)
}

// Check the original reply's IDs in one fresh snapshot alongside its grant.
// Drafts, new revisions and unrelated insertions leave this subset intact.
// Deletion (even followed by a same-title replacement) or suspension does not.
func (work *Workspace) CheckLibraryDelivery(ctx context.Context, request, _ protoreflect.Message) error {
	g, _ := ctx.Value(grantKey{}).(grant)
	if g.space == "" {
		return nil
	}
	space := field(request, "space_id")
	if g.library == nil || g.space != space {
		return Denied()
	}
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.recheck(ctx, space); err != nil {
			return err
		}
		if len(g.library) == 0 {
			return nil
		}
		current, err := work.readableItems(ctx, space)
		if err != nil {
			return err
		}
		visible := lo.Associate(current, func(item LibraryItem) (string, bool) { return item.ID, true })
		return requireAccess(containsEntries(visible, g.library))
	})
}

func (work *Workspace) checkEntryChange(ctx context.Context, space string, item LibraryItem, guard documentGuard) error {
	if guard != nil {
		if err := guard(ctx, space); err != nil {
			return err
		}
	}
	if item.Kind == "" {
		return work.checkSourceAccess(ctx, space, item.ID)
	}
	return nil
}
