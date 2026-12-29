package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	gen "example.com/wiki/internal/biz"
)

func (work *Workspace) Sync(ctx context.Context, id string, full bool) (Snapshot, int32, error) {
	var snap Snapshot
	var count int32
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		source, err := work.sources.GetSource(ctx, uuidFrom(id))
		if err != nil {
			return err
		}
		if err = work.check(ctx, source.SpaceId); err != nil {
			return err
		}
		snap, count, err = work.syncSource(ctx, source, full)
		return err
	})
	return snap, count, err
}
func uuidFrom(id string) uuid.UUID { value, _ := uuid.Parse(id); return value }

func skipSync(full bool, previous, next string) bool {
	return !full && previous == next
}

func (work *Workspace) syncSource(ctx context.Context, source *gen.Source, full bool) (Snapshot, int32, error) {
	config := source.Config
	raw, _ := json.Marshal([]any{source.Name, source.Tags, config})
	snap := Snapshot{ID: source.ID.String(), Content: config["content"], Cursor: digest(string(raw))[:24], Product: config["version"], Asset: config["asset"], Origin: config["url"]}
	if strings.TrimSpace(snap.Content) == "" {
		return snap, 0, invalid("请导入来源正文")
	}
	if skipSync(full, source.SyncCursor, snap.Cursor) {
		return snap, 0, nil
	}
	if err := work.store.Save(ctx, snap); err != nil {
		return snap, 0, err
	}
	source.SyncCursor = snap.Cursor
	_, err := work.sources.UpdateSource(ctx, source)
	return snap, 1, err
}
func (work *Workspace) History(ctx context.Context, space string, limit int) ([]Run, error) {
	if err := work.check(ctx, space); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		limit = 30
	}
	return work.store.History(ctx, space, limit)
}
func (work *Workspace) Retry(ctx context.Context, id string) (Run, int32, error) {
	space, ids, err := work.store.Failures(ctx, id)
	if err != nil {
		return Run{}, 0, err
	}
	count := len(ids)
	if count == 0 {
		return Run{}, 0, invalid("没有失败项")
	}
	if count > math.MaxInt32 {
		return Run{}, 0, invalid("重试项数量超过上限")
	}
	run, err := work.Refresh(ctx, space, true, ids)
	return run, int32(count), err
}
func (work *Workspace) Refresh(ctx context.Context, space string, full bool, ids []string) (Run, error) {
	if work.compilations == nil {
		return Run{}, errRuntimeUnavailable
	}
	job := refreshJob{ctx: ctx, space: space, full: full, ids: slices.Clone(ids)}
	result, err := work.compilations.Call(ctx, job)
	if err != nil {
		return Run{}, err
	}
	return result.run, result.err
}

func refreshStatus(failed bool) string {
	if failed {
		return "failed"
	}
	return "succeeded"
}

// Hold the space lease until the worker has finished the transaction, even if
// the caller stops waiting for its reply.
func (work *Workspace) refresh(ctx context.Context, space string, full bool, ids []string) (Run, error) {
	if err := work.check(ctx, space); err != nil {
		return Run{}, err
	}
	work.mu.Lock()
	if id := work.active[space]; id != "" {
		work.mu.Unlock()
		return Run{ID: id, State: "running"}, nil
	}
	run := Run{ID: uuid.NewString(), Space: space, Started: time.Now(), Phase: "sync", State: "running"}
	work.active[space] = run.ID
	work.mu.Unlock()
	defer func() { work.mu.Lock(); delete(work.active, space); work.mu.Unlock() }()
	if err := work.store.Record(ctx, run, nil); err != nil {
		return run, err
	}
	failed, err := work.compile(ctx, &run, full, ids)
	run.State = refreshStatus(err != nil)
	run.Phase = "publish"
	if err != nil {
		run.Phase = "compile"
		run.Reason = err.Error()
		run.Changed = 0
	}
	run.Finished = time.Now()
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return run, work.store.Record(finishCtx, run, failed)
}

// Every source must have compiled successfully, even on a run with no changes.
func mayRecordPublication(failed int) bool {
	return failed == 0
}

func (work *Workspace) compile(ctx context.Context, run *Run, full bool, ids []string) ([]string, error) {
	var failed []string
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		sources, err := work.sources.ListSources(ctx, gen.ListScope("space_id", run.Space), gen.ListLimit(100000))
		if err != nil {
			return err
		}
		var first error
		for _, source := range sources {
			if ids != nil && !slices.Contains(ids, source.ID.String()) {
				continue
			}
			changed, err := work.compileSource(ctx, source, full)
			if err != nil {
				failed = append(failed, source.ID.String())
				if first == nil {
					first = fmt.Errorf("%s: %w", source.Name, err)
				}
			} else if changed {
				run.Changed++
			}
		}
		if mayRecordPublication(len(failed)) {
			return work.recordPublication(ctx, run.Space, run.ID)
		}
		return first
	})
	return failed, err
}

func reusePublication(full bool, published, current string, schemaVersion, version int64) bool {
	return !full && published == current && schemaVersion == version
}

func (work *Workspace) compileSource(ctx context.Context, source *gen.Source, full bool) (bool, error) {
	snap, _, err := work.syncSource(ctx, source, full)
	if err != nil {
		return false, err
	}
	if source.SourceType == "reference" {
		return false, nil
	}
	pub, err := work.store.Published(ctx, snap.ID)
	if err != nil {
		return false, err
	}
	schemaID := source.Config["schema_id"]
	version, err := work.validate(ctx, source, schemaID)
	if err != nil {
		return false, err
	}
	if reusePublication(full, pub.Cursor, snap.Cursor, pub.SchemaVersion, version) {
		return false, nil
	}
	return work.publishPage(ctx, source, snap, pub, schemaID, version)
}

// Each new cursor for a record gets its own page. Other types update in place.
func createPageVersion(pageID, schemaKind string) bool {
	return pageID == "" || schemaKind == "record"
}

func (work *Workspace) publishPage(ctx context.Context, source *gen.Source, snap Snapshot, pub Publication, schemaID string, version int64) (bool, error) {
	var err error
	page := &gen.WikiPage{SpaceId: source.SpaceId, PageKey: "sources/" + snap.ID, Title: source.Name, MarkdownBody: snap.Content, Summary: strings.SplitN(snap.Content, "\n", 2)[0], SourceRefs: []string{snap.ID + "@" + snap.Cursor}}
	page.SourceRefs, err = Cite(snap.Content, snap)
	if err != nil {
		return false, err
	}
	var schemaKind string
	if schemaID != "" {
		schema, lookupErr := work.schemas.GetMetaSchema(ctx, uuidFrom(schemaID))
		if lookupErr != nil {
			return false, lookupErr
		}
		page.PageKey = schema.SchemaKey + "/" + snap.ID
		schemaKind = schema.Kind
		if schemaKind == "record" {
			if pub.Cursor == snap.Cursor {
				return false, nil
			}
			page.PageKey = schema.SchemaKey + "/" + snap.ID + "/" + snap.Cursor
		}
	}
	if createPageVersion(pub.ID, schemaKind) {
		page, err = work.pages.CreateWikiPage(ctx, page)
	} else {
		page.ID = uuidFrom(pub.ID)
		page.Version = pub.Version
		page, err = work.pages.UpdateWikiPage(ctx, page)
	}
	if err != nil {
		return false, err
	}
	return true, work.store.Publish(ctx, snap.ID, Publication{ID: page.ID.String(), Cursor: snap.Cursor, Version: page.Version, Schema: schemaID, SchemaVersion: version})
}
func (work *Workspace) validate(ctx context.Context, source *gen.Source, id string) (int64, error) {
	if id == "" {
		return 0, nil
	}
	schema, err := work.schemas.GetMetaSchema(ctx, uuidFrom(id))
	if err != nil {
		return 0, err
	}
	if schema.SpaceId != source.SpaceId {
		return 0, gen.ErrMetaSchemaNotFound
	}
	if schema.InstancePolicy == "strict" && !includesChoice(schema.InstanceList, source.Name) {
		return 0, invalid("实体不在固定清单中")
	}
	var fields []Field
	var blocks []Field
	if json.Unmarshal(schema.Properties, &fields) != nil || json.Unmarshal(schema.Blocks, &blocks) != nil {
		return 0, gen.ErrMetaSchemaInvalidArgument
	}
	if err := work.validateFields(ctx, source, fields); err != nil {
		return 0, err
	}

	for _, block := range blocks {
		if block.Required && !strings.Contains(source.Config["content"], "# "+block.Title) {
			return 0, invalid("缺少章节 " + block.Title)
		}
	}
	return schema.Version, nil
}
func (work *Workspace) validateLinks(ctx context.Context, space string, field Field, value string) error {
	target, err := work.schemas.GetMetaSchema(ctx, uuidFrom(field.Target))
	if err != nil {
		return err
	}
	if target.SpaceId != space || target.Kind == "record" {
		return invalid("关联目标不是当前空间实体")
	}
	keys := choices(value)
	if !field.Multiple && len(keys) > 1 {
		return invalid("只允许关联一个实体")
	}
	pages, err := work.pages.ListWikiPages(ctx, gen.ListScope("space_id", space), gen.ListLimit(100000))
	if err != nil {
		return err
	}
	for _, key := range keys {
		if !slices.ContainsFunc(pages, func(page *gen.WikiPage) bool {
			return page.PageKey == strings.TrimSpace(key) && strings.HasPrefix(page.PageKey, target.SchemaKey+"/")
		}) {
			return invalid("找不到关联实体 " + key)
		}
	}
	return nil
}
func (work *Workspace) validateFields(ctx context.Context, source *gen.Source, fields []Field) error {
	for _, field := range fields {
		value := strings.TrimSpace(source.Config[field.Key])
		if value != "" && field.Policy == "strict" && !includesChoice(field.Options, value) {
			return invalid("属性不在固定取值内 " + field.Key)
		}
		if field.Type == "relation" && value != "" {
			if err := work.validateLinks(ctx, source.SpaceId, field, value); err != nil {
				return err
			}
		}
		if field.Required && strings.TrimSpace(source.Config[field.Key]) == "" {
			return invalid("缺少属性 " + field.Key)
		}
	}
	return nil
}
