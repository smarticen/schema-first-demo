package biz

import (
	"context"
	"errors"

	"example.com/wiki/app/internal/connector"
	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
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
	return db.Q(ctx).SaveReceipt(ctx, queries.SaveReceiptParams{
		SourceID:   r.id,
		ExternalID: item.Key,
		Revision:   item.Revision,
		SpaceID:    space,
		Digest:     sha,
		Filename:   item.Filename,
	})
}

// Consult the same identity as checkRevision. There is no successful
// parser fingerprint yet, so no observed_parses or file_revisions row.
func (r *importRun) bindOriginal(ctx context.Context, item connector.Item, sha string) error {
	db := r.work.store
	if err := db.Q(ctx).NoteRemote(ctx, queries.NoteRemoteParams{
		SourceID:       r.id,
		ExternalID:     item.Key,
		Revision:       item.Revision,
		OriginalDigest: sha,
		Ordinal:        item.Ordinal,
	}); err != nil {
		return err
	}
	var stored string
	var ordinal int64
	remoteIdentityRow, err := ops.SourceID(r.id).ExternalID(item.Key).RemoteIdentity(ctx, db.Q(ctx), item.Revision)
	if err != nil {
		return err
	}
	stored, ordinal = remoteIdentityRow.OriginalDigest, remoteIdentityRow.Ordinal
	if stored != sha || ordinal != item.Ordinal {
		return errRevisionConflict
	}
	return nil
}
