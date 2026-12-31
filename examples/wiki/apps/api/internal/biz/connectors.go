package biz

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/connector"
	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	"example.com/wiki/internal/ingest"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"
)

func isRoot(s *domain.Source) bool {
	return connector.Known(s.SourceType) && !storedDocument(s)
}
func sameBinding(a, b *domain.Source) bool {
	return a.SourceType == b.SourceType && lo.EveryBy([]string{"connection", "root", "prefix"}, func(k string) bool {
		return a.Config[k] == b.Config[k]
	})
}
func validateRoot(s *domain.Source) error {
	for key := range s.Config {
		switch key {
		case "connection", "root", "prefix", "paused":
		default:
			return invalid("只允许连接名称、同步范围与暂停标记，凭据需由部署环境提供")
		}
	}
	if _, err := connector.Open(s.SpaceId, s.SourceType, s.Config); err != nil {
		return invalid(err.Error())
	}
	return nil
}

type importRun struct {
	batch           *syncBatch
	attempt         string
	held            []obligation
	holding         map[[2]string]bool
	reusable        map[string]bool
	work            *Workspace
	root            *domain.Source
	id              string
	docs            map[string]*source.ConnectorItem
	known, seen     map[string]string
	originals       map[string]string
	problems        map[string]bool
	retryEverything bool
	count           int32
}

func (r *importRun) load(ctx context.Context, full bool) error {
	items, err := r.work.activeConnectorItems(ctx, r.id)
	if err != nil {
		return err
	}
	r.docs = lo.KeyBy(items, func(v *source.ConnectorItem) string { return v.ExternalId })
	r.known = lo.SliceToMap(items, func(v *source.ConnectorItem) (string, string) {
		return v.ExternalId, lo.Ternary(full, "", v.Version)
	})
	r.originals = make(map[string]string, len(items))
	err = readRows(r.work.store.Q(ctx).MirrorFiles(ctx, r.id)).each(func(record queries.MirrorFilesRow) error {
		r.originals[record.ExternalID] = record.Digest
		switch record.Parser {
		case ingest.Revision:
		case "wiki-parser/1", "wiki-parser/2", "wiki-parser/3":
			r.retry(record.ExternalID)
		default:
			return invalid("已保存的解析代次不可用，请核对服务版本")
		}
		return nil
	})
	if err != nil {
		return err
	}
	// The recent list presented by DescribeConnector is bounded. Retry all
	// unresolved items, including those with no previously known document.
	r.problems, err = querySet(r.work.store.Q(ctx).RetryConnectorIssues(ctx, r.id))
	if err != nil {
		return err
	}
	for key := range r.problems {
		if key != "" {
			r.retry(key)
		}
	}
	return r.begin(ctx)
}

func (r *importRun) retry(key string) {
	if doc := r.docs[key]; doc != nil {
		r.known[key] = ""
		if doc.Container != "" {
			r.known[doc.Container] = ""
		}
	} else if r.root.SourceType == "feishu" && !r.retryEverything {
		r.retryEverything = true
		// An attachment can fail before its first successful revision.
		// Only a new enumeration of its parent will rediscover it.
		for id := range r.known {
			r.known[id] = ""
		}
	}
}

func (batch *syncBatch) pull(ctx context.Context, input *domain.Source, full bool) (Snapshot, int32, error) {
	work := batch.work
	result := Snapshot{Space: input.SpaceId, ID: input.ID.String(), Cursor: input.SyncCursor}
	if _, busy := work.pulling.LoadOrStore(input.ID, true); busy {
		return result, 0, invalid("此来源正在同步")
	}
	defer work.pulling.Delete(input.ID)
	root, err := work.sources.GetSource(ctx, input.ID)
	if err != nil || root.SpaceId != input.SpaceId || !isRoot(root) {
		return result, 0, domain.ErrSourceNotFound
	}
	if root.Config["paused"] == "true" {
		return result, 0, nil
	}
	r := &importRun{batch: batch, work: work, root: root, id: root.ID.String()}
	client, err := connector.Open(root.SpaceId, root.SourceType, root.Config)
	if err != nil {
		// Do not record a failure for a connection changed while it was opening.
		if writeErr := r.transaction(ctx, func(ctx context.Context) error {
			return r.parentIssue(ctx, "", err)
		}); writeErr != nil {
			return result, 0, writeErr
		}
		return result, 0, invalid(err.Error())
	}
	if err = r.load(ctx, full); err != nil {
		return result, 0, err
	}
	sink := r.sink(ctx)
	sink.Observe = func(item connector.Item) error { return r.observe(ctx, item) }
	sink.Accept = func(item connector.Item) error { return r.take(ctx, item) }
	sink.Reuse = r.reuse
	err = client.Walk(ctx, r.known, sink)
	if err == nil {
		err = r.confirm(ctx, client)
	}
	result.Cursor, err = r.finish(ctx, err)
	return result, r.count, err
}

// Both traversals enforce the same page and access barriers. Only the
// initial traversal may accept a new revision or reuse a previous parse.
func (r *importRun) sink(ctx context.Context) connector.Sink {
	return connector.Sink{
		ObservePage:    func(items []connector.Item) error { return r.observePage(ctx, items) },
		Suspend:        func(parent string) error { return r.suspendBranches(ctx, []string{parent}) },
		SuspendMissing: func(confirmed map[string]bool) error { return r.suspendMissing(ctx, confirmed) },
	}
}

func (r *importRun) parentIssue(ctx context.Context, key string, problem error) error {
	return ops.ParentID(r.id).ExternalID(key).ParentIssue(ctx, r.work.store.Q(ctx), encodeProblem(problem))
}

func (r *importRun) transaction(ctx context.Context, action func(context.Context) error) error {
	return r.batch.commit(ctx, func(ctx context.Context) error {
		current, err := r.work.sources.GetSource(ctx, r.root.ID)
		if err != nil || current.SpaceId != r.root.SpaceId || current.SyncCursor != r.root.SyncCursor ||
			!sameBinding(current, r.root) || current.Config["paused"] == "true" {
			return invalid("同步期间来源已变更或移除")
		}
		r.root = current
		return action(ctx)
	})
}

func (r *importRun) finish(ctx context.Context, walkErr error) (string, error) {
	cursor := r.root.SyncCursor
	err := r.transaction(ctx, func(ctx context.Context) error {
		if walkErr == nil || errors.Is(walkErr, connector.ErrLost) {
			if err := r.retireMissing(ctx, walkErr != nil); err != nil {
				return err
			}
		}
		if walkErr != nil {
			return r.incomplete(ctx, walkErr)
		}
		if err := r.clearProblems(ctx); err != nil || len(r.problems) > 0 {
			return err
		}
		if err := r.release(ctx); err != nil {
			return err
		}
		cursor = digestJSON(r.seen)
		if r.root.SyncCursor == cursor {
			return nil
		}
		r.root.SyncCursor = cursor
		_, err := r.work.sources.UpdateSource(ctx, r.root)
		return err
	})
	if err != nil {
		return "", err
	}
	if walkErr != nil {
		return cursor, invalid(walkErr.Error())
	}
	if len(r.problems) > 0 {
		return cursor, invalid("部分文档处理失败，已保留上次成功的修订")
	}
	return cursor, nil
}

func (r *importRun) clearProblems(ctx context.Context) error {
	for k := range r.problems {
		if _, exists := r.seen[k]; exists {
			continue
		}
		if err := r.resolve(ctx, k); err != nil {
			return err
		}
	}
	return nil
}
func (r *importRun) resolve(ctx context.Context, key string) error {
	delete(r.problems, key)
	return ops.ParentID(r.id).ResolveParentIssue(ctx, r.work.store.Q(ctx), key)
}

func (r *importRun) retireMissing(ctx context.Context, all bool) error {
	var lost []*domain.Source
	var err error
	if all {
		lost, err = r.work.family(ctx, r.root)
	} else {
		keys := lo.FilterKeys(r.docs, func(key string, _ *source.ConnectorItem) bool { return !lo.HasKey(r.seen, key) })
		lost, err = r.ownedDocuments(ctx, keys)
	}
	if err != nil {
		return err
	}
	r.count += int32(min(len(lost), connector.MaxLimit))
	return r.work.withdrawGroup(ctx, r.root, lost)
}

func (work *Workspace) synchronize(ctx context.Context, run *Run, full bool, ids []string) ([]string, string, error) {
	space := run.Space
	sources, err := work.originals(ctx, space)
	if err != nil {
		return nil, "", err
	}
	batch, err := work.newBatch(ctx, space)
	if err != nil {
		return nil, "", err
	}
	sources = slices.DeleteFunc(sources, func(root *domain.Source) bool {
		return !isRoot(root) || root.Config["paused"] == "true"
	})
	if len(sources) == 0 {
		return nil, "", nil
	}
	// Only IDs are durable. Historical titles and paths can become private.
	run.Sources = lo.Map(sources, func(root *domain.Source, _ int) SourceProgress {
		return SourceProgress{ID: root.ID.String(), State: domain.RefreshStateRunning}
	})
	var mu sync.Mutex
	save := func() error {
		return updateOneRun(ops.SpaceID(space).ID(run.ID).SetSourceProgress(ctx, work.store.Q(ctx), definitionText(run.Sources)))
	}
	if err := save(); err != nil {
		return nil, "", err
	}
	group := new(errgroup.Group)
	group.SetLimit(4)
	failures := make([]string, len(sources))
	for i, root := range sources {
		group.Go(func() error {
			_, _, e := batch.pull(ctx, root, forceSync(full, ids, root.ID.String()))
			if e != nil {
				failures[i] = root.Name + " · " + problemMessage(e)
			}
			mu.Lock()
			defer mu.Unlock()
			run.Sources[i].State = lo.Ternary(e == nil, domain.RefreshStateSucceeded, domain.RefreshStateFailed)
			return save()
		})
	}
	if err = group.Wait(); err != nil {
		return nil, "", err
	}
	var failed, notes []string
	for i, msg := range failures {
		if msg != "" {
			failed = append(failed, run.Sources[i].ID)
			notes = append(notes, msg)
		}
	}
	return failed, strings.Join(notes, "，"), nil
}

func (work *Workspace) originals(ctx context.Context, space string) ([]*domain.Source, error) {
	sources, err := work.sources.ListSources(ctx, aipquery.ListScope("space_id", space), aipquery.ListLimit(100000))
	if err != nil {
		return nil, err
	}
	n, err := work.store.Q(ctx).OriginalCount(ctx, space)
	if err == nil && n != int64(len(sources)) {
		err = invalid("原稿清单不完整，已中止发布")
	}
	return discardOnError(sources, err)
}
func forceSync(full bool, ids []string, id string) bool {
	return full && (ids == nil || slices.Contains(ids, "*") || slices.Contains(ids, id))
}
