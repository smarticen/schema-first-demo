package biz

import (
	"context"
	"errors"

	ops "example.com/wiki/internal/operations"
	"example.com/wiki/internal/connector"
)

// The transport returns a nil body on a short read, failure, or denial.
// A parse error can also describe an unsupported format never downloaded.
// Neither is a complete original, even if the listing named a revision.
func receivedUnparsed(item connector.Item) bool {
	var parse *connector.ParseError
	return item.Body != nil && errors.As(item.Issue, &parse) &&
		!errors.Is(item.Issue, connector.ErrIncomplete) && !errors.Is(item.Issue, connector.ErrLost)
}

// The source fence, bytes, first named observation and problem are committed
// together. An unversioned download has no provider head until hydration
// succeeds. Archive by digest without assigning such a head prematurely.
func (r *importRun) retainOriginal(ctx context.Context, item connector.Item) error {
	if !receivedUnparsed(item) {
		return nil
	}
	sha := digest(string(item.Body))
	if item.Revision != "" {
		if err := r.bindOriginal(ctx, item, sha); err != nil {
			return err
		}
	}
	db, space := r.work.store, r.root.SpaceId
	if err := ops.SpaceID(space).Digest(sha).StoreObject(ctx, db.Q(ctx), item.Body); err != nil {
		return err
	}
	if _, err := readObject(ctx, db, space, sha); err != nil {
		return err
	}
	return ops.SpaceID(space).Digest(sha).
		ExternalID(item.Key).Filename(item.Filename).
		Revision(item.Revision).SourceID(r.id).SaveReceipt(ctx, db.Q(ctx))
}

// Consult the same identity as checkRevision. There is no successful
// parser fingerprint yet, so no observed_parses or file_revisions row.
func (r *importRun) bindOriginal(ctx context.Context, item connector.Item, sha string) error {
	db := r.work.store
	if err := ops.SourceID(r.id).ExternalID(item.Key).Ordinal(item.Ordinal).
		OriginalDigest(sha).Revision(item.Revision).NoteRemote(ctx, db.Q(ctx)); err != nil {
		return err
	}
	row, err := ops.SourceID(r.id).ExternalID(item.Key).RemoteIdentity(ctx, db.Q(ctx), item.Revision)
	if err != nil {
		return err
	}
	if row.OriginalDigest != sha || row.Ordinal != item.Ordinal {
		return errRevisionConflict
	}
	return nil
}
