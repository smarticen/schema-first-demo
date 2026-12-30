package biz

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"example.com/wiki/app/internal/connector"
	"example.com/wiki/app/internal/ingest"
	ops "example.com/wiki/gen/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/google/uuid"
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
	if err != nil {
		return nil, err
	}
	return &syncBatch{work: work, space: space, base: c}, nil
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

func (r *importRun) begin(ctx context.Context, batch *syncBatch) error {
	r.batch = batch
	r.attempt = uuid.NewString()
	return r.transaction(ctx, func(ctx context.Context) error {
		tasks, err := obligations(ctx, r.work.store, r.root.SpaceId)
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
		if task.source != r.id {
			continue
		}
		r.held = append(r.held, task)
		key := task.document
		if key == "" {
			continue
		}
		ok, seen := r.reusable[key]
		r.reusable[key] = (!seen || ok) && task.revision != "" && task.revision == r.known[key] && r.originals[key] != "" && !r.problems[key]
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
	task := obligation{source: r.id, document: id, revision: revision, attempt: r.attempt, detail: reason}
	if err := task.open(ctx, r.work.store, r.root.SpaceId); err != nil {
		return err
	}
	if r.holding == nil {
		r.holding = map[[2]string]bool{}
	}
	r.holding[key] = true
	r.held = append(r.held, task)
	return nil
}

// Close exactly the obligations observed by this particular attempt.
// Only the terminal page can account for omissions or deleted documents.
func (r *importRun) release(ctx context.Context) error {
	for _, task := range r.held {
		if err := task.close(ctx, r.work.store, r.root.SpaceId); err != nil {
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
		key, needed := r.pendingKey(item)
		if needed && !r.holding[key] {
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

func (r *importRun) pendingKey(item connector.Item) ([2]string, bool) {
	key := [2]string{item.Key, item.Revision}
	if r.conflicts(item) {
		return [2]string{item.Key, ""}, true
	}
	if r.sameOpaqueBody(item) {
		return key, false
	}
	old := r.docs[item.Key]
	return key, old == nil || old.Version != item.Revision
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
	if r.holding[[2]string{item.Key, item.Revision}] {
		return nil
	}
	old := r.docs[item.Key]
	if old != nil && old.Version == item.Revision && item.Issue == nil {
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
	fingerprint := digest(string(definitionJSON([]any{f.SHA, f.MIME, f.Content, media, f.Locations})))
	db := r.work.store
	if err := db.Q(ctx).NoteRemote(ctx, queries.NoteRemoteParams{
		SourceID:       r.id,
		ExternalID:     item.Key,
		Revision:       item.Revision,
		OriginalDigest: f.SHA,
		Ordinal:        item.Ordinal,
	}); err != nil {
		return err
	}
	if err := db.Q(ctx).NoteParse(ctx, queries.NoteParseParams{
		SourceID:   r.id,
		ExternalID: item.Key,
		Revision:   item.Revision,
		Parser:     ingest.Revision,
		Digest:     fingerprint,
	}); err != nil {
		return err
	}
	var originalSHA, observed string
	var ordinal, latest int64
	remoteDigestRow, err := db.Q(ctx).RemoteDigest(ctx, queries.RemoteDigestParams{
		SourceID:   r.id,
		ExternalID: item.Key,
		Revision:   item.Revision,
		Parser:     ingest.Revision,
	})
	if err != nil {
		return err
	}
	originalSHA = remoteDigestRow.OriginalDigest
	observed = remoteDigestRow.Digest
	ordinal = remoteDigestRow.Ordinal
	latest = remoteDigestRow.LatestOrdinal
	if originalSHA != f.SHA || observed != fingerprint || ordinal != item.Ordinal || item.Ordinal < latest {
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
	err := client.Walk(ctx, maps.Clone(r.seen), connector.Sink{
		ObservePage: func(items []connector.Item) error { return r.observePage(ctx, items) },
		Accept: func(item connector.Item) error {
			return r.confirmItem(ctx, pending, item)
		},
		Suspend:        func(parent string) error { return r.suspendBranch(ctx, parent) },
		SuspendMissing: func(confirmed map[string]bool) error { return r.suspendMissing(ctx, confirmed) },
	})
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		return nil
	}
	// A second complete enumeration can confirm a removal but can never
	// grant access based on a stale result from the first one.
	for k := range pending {
		if err = r.problem(ctx, connector.Item{Key: k, Issue: connector.ErrLost}); err != nil {
			return err
		}
	}
	return connector.ErrIncomplete
}

func (r *importRun) confirmProblem(ctx context.Context, item connector.Item) error {
	if err := r.problem(ctx, item); err != nil {
		return err
	}
	return connector.ErrIncomplete
}

func (r *importRun) confirmItem(ctx context.Context, pending map[string]string, item connector.Item) error {
	rev, ok := pending[item.Key]
	if errors.Is(item.Issue, connector.ErrLost) {
		if !ok {
			return nil
		}
		return r.confirmProblem(ctx, item)
	}
	// The confirmation pass may be the first to receive a new original.
	if receivedUnparsed(item) {
		return r.confirmProblem(ctx, item)
	}
	if !ok {
		return connector.ErrIncomplete
	}
	if r.conflicts(item) || item.Revision != "" && item.Revision != rev {
		if err := r.quarantine(ctx, item.Key); err != nil {
			return err
		}
		return connector.ErrIncomplete
	}
	if item.Issue != nil || !item.Unchanged && item.Revision == "" {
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
	return ops.ParentID(r.id).ExternalID("").ParentIssue(ctx, r.work.store.Q(ctx), encodeProblem(walkErr))
}
