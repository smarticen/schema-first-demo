package biz

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"example.com/wiki/app/internal/connector"
	"example.com/wiki/app/internal/ingest"
	ops "example.com/wiki/gen/operations"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

// Network requests proceed in parallel. Only commits made by this batch
// can advance its expected state. Independent writes force a new traversal.
type syncBatch struct {
	mu    sync.Mutex
	space string
	work  *Workspace
	base  readCut
}

func (work *Workspace) newBatch(ctx context.Context, space string) (*syncBatch, error) {
	c, err := work.cut(ctx, space)
	return discardOnError(&syncBatch{work: work, space: space, base: c}, err)
}

func (b *syncBatch) commit(ctx context.Context, action func(context.Context) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var next readCut
	err := b.work.store.InTx(ctx, func(ctx context.Context) error {
		before, err := b.work.cut(ctx, b.space)
		if err != nil {
			return err
		}
		if before.Inputs != b.base.Inputs || before.Permission != b.base.Permission {
			return invalid("同步的来源或授权基准已变化，请重新同步")
		}
		if err = b.work.check(ctx, b.space); err != nil {
			return err
		}
		if err = action(ctx); err != nil {
			return err
		}
		next, err = b.work.cut(ctx, b.space)
		return err
	})
	if err == nil {
		b.base = next
	}
	return err
}

func (r *importRun) begin(ctx context.Context) error {
	r.seen = make(map[string]string, len(r.docs))
	r.holding = map[[2]string]bool{}
	r.attempt = uuid.NewString()
	return r.transaction(ctx, func(ctx context.Context) error {
		tasks, err := r.work.store.Q(ctx).PendingEvidence(ctx, r.root.SpaceId)
		if err != nil {
			return err
		}
		r.restoreTasks(tasks)
		return nil
	})
}

// KMS offsets and Feishu page tokens do not identify a stable snapshot.
// Replay the inventory from the root. An unfinished item always needs its
// body again. A successful parse may be reused only after validating the
// fresh bytes, and only if every outstanding observation agrees.
func (r *importRun) restoreTasks(tasks []obligation) {
	r.reusable = map[string]bool{}
	for _, task := range tasks {
		if task.SourceID != r.id {
			continue
		}
		r.held = append(r.held, task)
		key := task.DocumentID
		if key == "" {
			continue
		}
		r.reusable[key] = lo.ValueOr(r.reusable, key, true) && task.Revision != "" && task.Revision == r.known[key] &&
			r.originals[key] != "" && !r.problems[key]
	}
	for key := range r.reusable {
		r.retry(key)
	}
}

func (r *importRun) reuse(item connector.Item) bool {
	if !r.reusable[item.Key] || item.Kind != "attachment" || item.Body == nil || item.Revision == "" || !ingest.SelfContained(item.Filename) {
		return false
	}
	old := r.docs[item.Key]
	return old != nil && old.Version == item.Revision && old.Container == item.Container && digest(string(item.Body)) == r.originals[item.Key]
}

func (r *importRun) hold(ctx context.Context, id, revision, reason string) error {
	key := [2]string{id, revision}
	if r.holding[key] {
		return nil
	}
	task := obligation{SourceID: r.id, DocumentID: id, Revision: revision, Attempt: r.attempt, Detail: reason}
	if err := openObligation(ctx, r.work.store, r.root.SpaceId, task); err != nil {
		return err
	}
	r.holding[key] = true
	r.held = append(r.held, task)
	return nil
}

// Close exactly the obligations observed by this particular attempt.
// Only the terminal page can account for omissions or deleted documents.
func (r *importRun) release(ctx context.Context) error {
	for _, task := range r.held {
		if err := closeObligation(ctx, r.work.store, r.root.SpaceId, task); err != nil {
			return err
		}
	}
	return nil
}

// Stage every changed key from this response under one checked cut.
// No body or attachment can start while a later known change on the
// same page has no durable obligation. A claimed unchanged revision
// still has its actual body checked if the provider returned it.
func (r *importRun) observePage(ctx context.Context, items []connector.Item) error {
	var keys [][2]string
	for _, item := range items {
		key := [2]string{item.Key, item.Revision}
		if r.conflicts(item) {
			key[1] = ""
		} else if r.sameOpaqueBody(item) || r.sameVersion(item) {
			continue
		}
		if !r.holding[key] {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	return r.transaction(ctx, func(ctx context.Context) error {
		for _, key := range keys {
			if err := r.hold(ctx, key[0], key[1], documentPending); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *importRun) sameOpaqueBody(item connector.Item) bool {
	return item.Revision == "" && item.Body != nil && r.originals[item.Key] == digest(string(item.Body))
}

const documentPending = "来源有更新，等待完整同步与核对"

// Versioned providers notify before fetching their body. For an opaque
// website without a counter, compare the original bytes before parsing,
// and compare the media-aware fingerprint again after hydration.
func (r *importRun) observe(ctx context.Context, item connector.Item) error {
	if r.conflicts(item) {
		return r.quarantine(ctx, item.Key)
	}
	if r.sameOpaqueBody(item) {
		return nil
	}
	return r.changed(ctx, item)
}

func (r *importRun) changed(ctx context.Context, item connector.Item) error {
	if r.holding[[2]string{item.Key, item.Revision}] || r.sameVersion(item) && item.Issue == nil {
		return nil
	}
	return r.transaction(ctx, func(ctx context.Context) error {
		return r.hold(ctx, item.Key, item.Revision, documentPending)
	})
}

var errRevisionConflict = errors.New("远端修订回退或同一修订的内容不一致，需重新核对")

func (r *importRun) checkRevision(ctx context.Context, item connector.Item, f original) error {
	if item.Revision == "" {
		return invalid("远端没有可核对的修订")
	}
	// A new grant gets a new local media URL. Compare only the remote
	// observation, while retaining the image digests and positions.
	media := slices.Clone(f.Media)
	for i := range media {
		media[i].ID = ""
	}
	// A provider may rotate its locator without changing the original.
	fingerprint := digestJSON([]any{f.SHA, f.MIME, f.Content, media, f.Locations})
	db := r.work.store
	if err := ops.SourceID(r.id).ExternalID(item.Key).Ordinal(item.Ordinal).
		OriginalDigest(f.SHA).Revision(item.Revision).NoteRemote(ctx, db.Q(ctx)); err != nil {
		return err
	}
	if err := ops.Digest(fingerprint).ExternalID(item.Key).Parser(ingest.Revision).
		Revision(item.Revision).SourceID(r.id).NoteParse(ctx, db.Q(ctx)); err != nil {
		return err
	}
	row, err := ops.SourceID(r.id).ExternalID(item.Key).
		Parser(ingest.Revision).Revision(item.Revision).RemoteDigest(ctx, db.Q(ctx))
	if err != nil {
		return err
	}
	if row.OriginalDigest != f.SHA || row.Digest != fingerprint || row.Ordinal != item.Ordinal || item.Ordinal < row.LatestOrdinal {
		return errRevisionConflict
	}
	return nil
}

// Opaque revisions have no intrinsic order. For an unconfirmed change set
// compare the whole provider inventory again. Versioned connectors reuse
// metadata-only responses, without re-downloading unchanged attachments.
func (r *importRun) confirm(ctx context.Context, client connector.Connector) error {
	for k := range r.problems {
		if _, ok := r.seen[k]; ok {
			return nil
		}
	}
	if len(r.held) == 0 && len(r.docs) == len(r.seen) {
		return nil
	}
	pending := maps.Clone(r.seen)
	sink := r.sink(ctx)
	sink.Accept = func(item connector.Item) error { return r.confirmItem(ctx, pending, item) }
	if err := client.Walk(ctx, maps.Clone(r.seen), sink); err != nil || len(pending) == 0 {
		return err
	}
	// A second complete enumeration can confirm a removal but can never
	// grant access based on a stale result from the first one.
	for k := range pending {
		if err := r.problem(ctx, connector.Item{Key: k, Issue: connector.ErrLost}); err != nil {
			return err
		}
	}
	return connector.ErrIncomplete
}

func (r *importRun) confirmItem(ctx context.Context, pending map[string]string, item connector.Item) error {
	rev, ok := pending[item.Key]
	lost := errors.Is(item.Issue, connector.ErrLost)
	switch {
	case lost && !ok:
		return nil
	case lost || receivedUnparsed(item):
		// Confirmation may be the first pass to receive a new original.
		return cmp.Or(r.problem(ctx, item), connector.ErrIncomplete)
	case !ok:
		return connector.ErrIncomplete
	case r.conflicts(item) || item.Revision != "" && item.Revision != rev:
		return cmp.Or(r.quarantine(ctx, item.Key), connector.ErrIncomplete)
	case item.Issue != nil || !item.Unchanged && item.Revision == "":
		return connector.ErrIncomplete
	}
	delete(pending, item.Key)
	return nil
}

func (r *importRun) incomplete(ctx context.Context, walkErr error) error {
	if errors.Is(walkErr, connector.ErrLost) {
		if err := r.release(ctx); err != nil {
			return err
		}
	} else if len(r.seen) > 0 || errors.Is(walkErr, connector.ErrIncomplete) {
		if err := r.hold(ctx, "", "", "遍历或来源复核尚未完成"); err != nil {
			return err
		}
	}
	return r.parentIssue(ctx, "", walkErr)
}
