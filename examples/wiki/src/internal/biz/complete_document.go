package biz

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	kerrors "github.com/go-kratos/kratos/v3/errors"

	"example.com/wiki/app/internal/document"
	"example.com/wiki/app/internal/realtime"
	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
)

// Reconstructed inside the transaction that uses it. The complete version
// and the sequence in the Yjs log are independent clocks.
type draft struct {
	key            realtime.Key
	title, version string
	sequence       int64
	doc            *document.Replica
	lines          []document.Line
	dirty          bool
}

func bodyDigest(title string, lines []document.Line) string {
	return digest(string(definitionJSON([]any{title, lines})))
}

func (data *State) documentRevision(ctx context.Context, key realtime.Key) (draft, string, error) {
	d := draft{key: key}
	var saved string
	documentRevisionRow, err := ops.SpaceID(key.Space).DocumentRevision(ctx, data.Q(ctx), key.ID)
	if err == nil {
		d.title = documentRevisionRow.Title
		saved = documentRevisionRow.CompletedBody
		d.version = documentRevisionRow.SyncCursor
	}
	if errors.Is(err, sql.ErrNoRows) {
		return d, "", gen.ErrSourceNotFound
	}
	return d, saved, err
}

func (data *State) documentDraft(ctx context.Context, key realtime.Key) (draft, error) {
	d, saved, err := data.documentRevision(ctx, key)
	if err != nil {
		return d, err
	}
	d.doc, d.sequence, err = data.loadReplica(ctx, key.ID)
	if err != nil {
		return d, err
	}
	d.lines, err = d.doc.Lines()
	if err != nil {
		return d, invalid(err.Error())
	}
	if d.version == "" {
		// A newly created, empty editor starts without an original.
		d.dirty = strings.TrimSpace(documentText(d.lines, map[string]string{})) != ""
	} else {
		d.dirty = bodyDigest(d.title, d.lines) != saved
	}
	return d, nil
}

func draftConflict() error {
	return kerrors.Conflict("DRAFT_CHANGED", "文档已变化，请核对最新草稿后重新保存完整修订")
}

func (work *Workspace) requireEditor(ctx context.Context, space string) error {
	return work.requireMemberPermission(ctx, space, "wiki:write")
}

func (d draft) matchesClick(req *wiki.SaveCompleteDocumentRequest) bool {
	return d.version == req.BaseVersion && d.sequence == req.Sequence && d.title == req.Title &&
		d.doc.Matches(req.Snapshot) && d.doc.MatchesOrder(d.lines, req.OrderedIds)
}

// This check and the write must see the same database snapshot. The body
// is read exclusively from the durable replica. The client supplies a Yjs
// snapshot as a precondition, never the new searchable body.
func (work *Workspace) SaveCompleteDocument(ctx context.Context, req *wiki.SaveCompleteDocumentRequest) (*wiki.SaveCompleteDocumentResponse, error) {
	key, err := documentRoom(ctx, req.SpaceId, req.Id)
	if err != nil {
		return nil, err
	}
	out := &wiki.SaveCompleteDocumentResponse{}
	err = work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.requireEditor(ctx, key.Space); err != nil {
			return err
		}
		d, err := work.store.documentDraft(ctx, key)
		if err != nil {
			return err
		}
		if !d.matchesClick(req) {
			return draftConflict()
		}
		if !d.dirty && d.version == "" {
			return invalid("请先输入正文")
		}
		out.Version, err = work.store.completeDraft(ctx, d, nil)
		if err != nil || out.Version == d.version {
			return err
		}
		return work.store.Log(ctx, key.Space, User(ctx).Email, "document.complete", key.ID+"@"+out.Version)
	})
	return out, err
}

// Creation with a nonempty initial body and authorized agent submissions
// are explicit complete imports. Neither WebSocket nor SyncDocument calls
// this path.
func (data *State) importDocument(ctx context.Context, change Mutation) error {
	if err := data.writeMutation(ctx, change); err != nil {
		return err
	}
	d, err := data.documentDraft(ctx, realtime.Key{Space: change.Space, ID: change.ID})
	if err != nil {
		return err
	}
	_, err = data.completeDraft(ctx, d, change.basis)
	return err
}

func (data *State) completeDraft(ctx context.Context, d draft, basis *caseBasis) (string, error) {
	if !d.dirty {
		return d.version, nil
	}
	key := d.key
	previous, attrs, err := data.documentConfig(ctx, key.ID, key.Space)
	if err != nil {
		return "", err
	}
	if d.version != previous {
		return "", draftConflict()
	}
	if err = data.attachCaseBasis(ctx, d, attrs, basis); err != nil {
		return "", err
	}
	text := documentText(d.lines, attrs)
	snap := nativeSnapshot(key.Space, key.ID, d.title, text, attrs)
	// A restoration after a later commit is a new observation. The Yjs
	// checkpoint is not a revision ID, and neither are the comments.
	fingerprint := bodyDigest(d.title, d.lines)
	snap.Cursor = digest(string(definitionJSON([]any{previous, fingerprint, attrs})))
	if err = data.saveOriginal(ctx, snap, previous); err != nil {
		return "", err
	}
	return snap.Cursor, ops.SpaceID(key.Space).ID(key.ID).CompleteBody(ctx, data.Q(ctx), fingerprint)
}

func (data *State) saveOriginal(ctx context.Context, snap Snapshot, previous string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var err error
	if previous == "" {
		err = data.Q(ctx).InsertLibrarySource(ctx, queries.InsertLibrarySourceParams{
			ID:         snap.ID,
			SpaceID:    snap.Space,
			Name:       snap.Name,
			SourceType: snap.SourceType,
			Config:     "{}",
			SyncCursor: snap.Cursor,
			CreatedAt:  now,
			UpdatedAt:  now,
		})
	} else {
		err = data.Q(ctx).SaveDocumentCursor(ctx, queries.SaveDocumentCursorParams{
			Name:       snap.Name,
			SyncCursor: snap.Cursor,
			UpdatedAt:  now,
			ID:         snap.ID,
			SpaceID:    snap.Space,
		})
	}
	if err != nil {
		return err
	}
	if err = data.Save(ctx, snap); err != nil {
		return err
	}
	if err = invalidateRevision(ctx, data.Q(ctx), ops.SpaceID(snap.Space), ops.SourceID(snap.ID), snap.Cursor); err != nil {
		return err
	}
	return data.invalidateCopies(ctx, snap)
}
