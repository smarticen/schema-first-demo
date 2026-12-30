package biz

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"example.com/wiki/app/internal/connector"
	"example.com/wiki/app/internal/ingest"
	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
)

func isRoot(s *gen.Source) bool {
	return connector.Known(s.SourceType) && !storedDocument(s)
}
func sameBinding(a, b *gen.Source) bool {
	if a.SourceType != b.SourceType {
		return false
	}
	for _, k := range []string{"connection", "root", "prefix"} {
		if a.Config[k] != b.Config[k] {
			return false
		}
	}
	return true
}
func validateRoot(s *gen.Source) error {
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
	root            *gen.Source
	id              string
	docs            map[string]*source.ConnectorItem
	known, seen     map[string]string
	originals       map[string]string
	problems        map[string]bool
	retryEverything bool
	count           int32
}

func (work *Workspace) importer(ctx context.Context, root *gen.Source, full bool) (*importRun, error) {
	r := &importRun{work: work, root: root, id: root.ID.String(), docs: map[string]*source.ConnectorItem{},
		known: map[string]string{}, seen: map[string]string{}, problems: map[string]bool{}}
	items, err := work.connectorItems(ctx, r.id)
	if err != nil {
		return nil, err
	}
	for _, v := range items {
		if v.State != "active" {
			continue
		}
		r.docs[v.ExternalId] = v
		r.known[v.ExternalId] = v.Version
		if full {
			r.known[v.ExternalId] = ""
		}
	}
	r.originals = map[string]string{}
	err = each(ctx, work.store, gen.QueryMirrorFiles, func(row *sql.Rows) error {
		var key, parser, sha string
		if err := row.Scan(&key, &parser, &sha); err != nil {
			return err
		}
		r.originals[key] = sha
		if parser != ingest.Revision {
			if parser != "wiki-parser/1" && parser != "wiki-parser/2" && parser != "wiki-parser/3" {
				return invalid("已保存的解析代次不可用，请核对服务版本")
			}
			r.retry(key)
		}
		return nil
	}, r.id)
	if err != nil {
		return nil, err
	}
	if err = r.retryFailures(ctx); err != nil {
		return nil, err
	}
	return r, nil
}

// The recent list presented by DescribeConnector is deliberately bounded.
// A complete walk must account for every unresolved item, even when a past
// failure had no known document or when the remote item has since vanished.
func (r *importRun) retryFailures(ctx context.Context) error {
	return each(ctx, r.work.store, gen.QueryRetryConnectorIssues, func(row *sql.Rows) error {
		var key string
		if err := row.Scan(&key); err != nil {
			return err
		}
		r.problems[key] = true
		if key != "" {
			r.retry(key)
		}
		return nil
	}, r.id)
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

func (work *Workspace) pull(ctx context.Context, input *gen.Source, full bool) (Snapshot, int32, error) {
	batch, err := work.newBatch(ctx, input.SpaceId)
	if err != nil {
		return Snapshot{}, 0, err
	}
	return batch.pull(ctx, input, full)
}

func (batch *syncBatch) pull(ctx context.Context, input *gen.Source, full bool) (Snapshot, int32, error) {
	work := batch.work
	result := Snapshot{Space: input.SpaceId, ID: input.ID.String(), Cursor: input.SyncCursor}
	if _, busy := work.pulling.LoadOrStore(input.ID, true); busy {
		return result, 0, invalid("此来源正在同步")
	}
	defer work.pulling.Delete(input.ID)
	root, err := work.sources.GetSource(ctx, input.ID)
	if err != nil || root.SpaceId != input.SpaceId || !isRoot(root) {
		return result, 0, gen.ErrSourceNotFound
	}
	if root.Config["paused"] == "true" {
		return result, 0, nil
	}
	client, err := connector.Open(root.SpaceId, root.SourceType, root.Config)
	if err != nil {
		return result, 0, batch.openingFailure(ctx, root, err)
	}
	r, err := work.importer(ctx, root, full)
	if err != nil {
		return result, 0, err
	}
	if err = r.begin(ctx, batch); err != nil {
		return result, 0, err
	}
	err = client.Walk(ctx, r.known, connector.Sink{
		ObservePage:    func(items []connector.Item) error { return r.observePage(ctx, items) },
		Observe:        func(item connector.Item) error { return r.observe(ctx, item) },
		Accept:         func(item connector.Item) error { return r.take(ctx, item) },
		Suspend:        func(parent string) error { return r.suspendBranch(ctx, parent) },
		SuspendMissing: func(confirmed map[string]bool) error { return r.suspendMissing(ctx, confirmed) },
		Reuse:          r.reuse,
	})
	if err == nil {
		err = r.confirm(ctx, client)
	}
	result.Cursor, err = r.finish(ctx, err)
	return result, r.count, err
}

// Do not record a failure for a connection changed while it was opening.
func (batch *syncBatch) openingFailure(ctx context.Context, root *gen.Source, problem error) error {
	r := importRun{batch: batch, work: batch.work, root: root, id: root.ID.String()}
	err := r.transaction(ctx, func(ctx context.Context) error {
		return batch.work.store.Write(ctx, gen.QueryParentIssue, r.id, "", encodeProblem(problem))
	})
	if err != nil {
		return err
	}
	return invalid(problem.Error())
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
		if err := r.clearProblems(ctx); err != nil {
			return err
		}
		if len(r.problems) > 0 {
			return nil
		}
		if err := r.release(ctx); err != nil {
			return err
		}
		cursor = digest(string(definitionJSON(r.seen)))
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
	return r.work.store.Write(ctx, gen.QueryResolveParentIssue, r.id, key)
}

func (r *importRun) retireMissing(ctx context.Context, all bool) error {
	var lost []*gen.Source
	if all {
		docs, err := r.work.family(ctx, r.root)
		if err != nil {
			return err
		}
		lost = docs
	} else {
		for k, item := range r.docs {
			if _, exists := r.seen[k]; exists {
				continue
			}
			doc, err := r.owned(ctx, item)
			if err != nil {
				return err
			}
			lost = append(lost, doc)
		}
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
	sources = slices.DeleteFunc(sources, func(root *gen.Source) bool {
		return !isRoot(root) || root.Config["paused"] == "true"
	})
	if len(sources) == 0 {
		return nil, "", nil
	}
	progress := &progressWriter{run: run, db: work.store}
	for _, root := range sources {
		run.Sources = append(run.Sources, SourceProgress{ID: root.ID.String(), State: "running"})
	}
	if err := progress.save(ctx); err != nil {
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
			return progress.complete(ctx, i, e)
		})
	}
	if err = group.Wait(); err != nil {
		return nil, "", err
	}
	var failed, notes []string
	for i, msg := range failures {
		if msg != "" {
			failed = append(failed, sources[i].ID.String())
			notes = append(notes, msg)
		}
	}
	return failed, strings.Join(notes, "，"), nil
}

func (work *Workspace) originals(ctx context.Context, space string) ([]*gen.Source, error) {
	sources, err := work.sources.ListSources(ctx, gen.ListScope("space_id", space), gen.ListLimit(100000))
	if err != nil {
		return nil, err
	}
	var n int
	if err = work.store.One(ctx, gen.QueryOriginalCount, space).Scan(&n); err != nil {
		return nil, err
	}
	if n != len(sources) {
		return nil, invalid("原稿清单不完整，已中止发布")
	}
	return sources, nil
}
func forceSync(full bool, ids []string, id string) bool {
	return full && (ids == nil || slices.Contains(ids, "*") || slices.Contains(ids, id))
}
