package biz

import (
	"context"
	"errors"
	"maps"

	ops "example.com/wiki/internal/operations"
	"github.com/google/uuid"

	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	"example.com/wiki/internal/connector"
)

func (r *importRun) owned(ctx context.Context, item *source.ConnectorItem) (*domain.Source, error) {
	doc, err := r.work.sources.GetSource(ctx, uuidFrom(item.SourceId))
	if err != nil || doc.SpaceId != r.root.SpaceId || doc.Config["@parent"] != r.id {
		return nil, domain.ErrSourceNotFound
	}
	return doc, nil
}

// An unmirrored parent can still have children with local copies.
// Check ownership for every saved item before changing any grants.
func (r *importRun) ownedDocuments(ctx context.Context, keys []string) ([]*domain.Source, error) {
	docs := make([]*domain.Source, 0, len(keys))
	for _, key := range keys {
		if item := r.docs[key]; item != nil {
			doc, err := r.owned(ctx, item)
			if err != nil {
				return nil, err
			}
			docs = append(docs, doc)
		}
	}
	return docs, nil
}

// Some providers include a body even when they claim the revision
// is unchanged. An already received original outranks that shortcut.
func (r *importRun) conflicts(item connector.Item) bool {
	return item.Body != nil && r.sameVersion(item) && digest(string(item.Body)) != r.originals[item.Key]
}

func (r *importRun) sameVersion(item connector.Item) bool {
	old := r.docs[item.Key]
	return old != nil && item.Revision == old.Version
}

func (r *importRun) quarantine(ctx context.Context, key string) error {
	// An empty revision holds the document even when its claimed version
	// equals the previous cursor. Keep its previous immutable file intact.
	return r.problem(ctx, connector.Item{Key: key, Issue: errRevisionConflict})
}

func (r *importRun) take(ctx context.Context, item connector.Item) error {
	if _, seen := r.seen[item.Key]; seen || item.Key == "" {
		return connector.ErrIncomplete
	}
	if r.conflicts(item) {
		r.seen[item.Key] = item.Revision
		return r.quarantine(ctx, item.Key)
	}
	if item.Unchanged {
		if r.docs[item.Key] == nil {
			return connector.ErrIncomplete
		}
		r.seen[item.Key] = r.docs[item.Key].Version
		return nil
	}
	r.seen[item.Key] = item.Revision
	if err := r.changed(ctx, item); err != nil {
		return err
	}
	if item.Issue != nil {
		return r.problem(ctx, item)
	}
	s := Snapshot{ID: uuid.NewString(), Space: r.root.SpaceId, SourceType: r.root.SourceType, Name: item.Title, Origin: item.Origin}
	if old := r.docs[item.Key]; old != nil {
		s.ID = old.SourceId
	}
	f, err := prepareOriginal(s, item.Filename, item.Body, item.Parsed)
	if err != nil {
		item.Issue = &connector.ParseError{Cause: err}
		return r.problem(ctx, item)
	}
	err = r.transaction(ctx, func(ctx context.Context) error {
		return r.save(ctx, item, f)
	})
	if errors.Is(err, errRevisionConflict) {
		return r.quarantine(ctx, item.Key)
	}
	if err == nil {
		r.originals[item.Key] = f.SHA
	}
	return err
}

func (r *importRun) problem(ctx context.Context, item connector.Item) error {
	return r.transaction(ctx, func(ctx context.Context) error {
		if err := r.retainOriginal(ctx, item); err != nil {
			if !errors.Is(err, errRevisionConflict) {
				return err
			}
			item = connector.Item{Key: item.Key, Issue: errRevisionConflict}
		}
		return r.recordProblem(ctx, item)
	})
}

func (r *importRun) recordProblem(ctx context.Context, item connector.Item) error {
	if errors.Is(item.Issue, connector.ErrLost) {
		if old := r.docs[item.Key]; old != nil {
			doc, err := r.owned(ctx, old)
			if err != nil {
				return err
			}
			if err = r.work.withdraw(ctx, doc); err != nil {
				return err
			}
			r.count++
		}
		delete(r.seen, item.Key)
		delete(r.docs, item.Key)
		return r.resolve(ctx, item.Key)
	}
	if err := r.hold(ctx, item.Key, item.Revision, "有未处理的原件"); err != nil {
		return err
	}
	r.problems[item.Key] = true
	return r.parentIssue(ctx, item.Key, item.Issue)
}

func (r *importRun) save(ctx context.Context, item connector.Item, f original) error {
	if err := r.checkRevision(ctx, item, f); err != nil {
		return err
	}
	previous := ""
	config := map[string]string{"@parent": r.id}
	if old := r.docs[item.Key]; old != nil {
		doc, err := r.owned(ctx, old)
		if err != nil {
			return err
		}
		previous, config = doc.SyncCursor, doc.Config
	}
	maps.Copy(f.Attributes, config)
	f.Attributes["@container"] = item.Container
	f.Attributes["@external"] = item.Key
	f.Attributes["@revision"] = item.Revision
	saved, err := r.work.saveOriginal(ctx, f, config, previous)
	if err != nil {
		return err
	}
	if err = ops.ParentID(r.id).ExternalID(item.Key).
		Container(item.Container).Kind(item.Kind).RemoteCursor(item.Revision).
		SourceID(f.ID).RegisterMirror(ctx, r.work.store.Q(ctx)); err != nil {
		return err
	}
	r.docs[item.Key] = &source.ConnectorItem{ExternalId: item.Key, SourceId: f.ID, Version: item.Revision, Container: item.Container, Kind: item.Kind, State: "active"}
	if saved != previous {
		r.count++
	}
	return r.resolve(ctx, item.Key)
}
