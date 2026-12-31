package biz

import (
	"context"
	"encoding/json"
	"strings"

	"example.com/wiki/internal/domain"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/go-kratos/kratos/v3/errors"
	"github.com/samber/lo"
)

type review struct{ fingerprint, decision, reason string }

func (p *publicationPlan) loadFence(ctx context.Context, work *Workspace) error {
	cut, err := work.cut(ctx, p.space)
	if err != nil {
		return err
	}
	p.generation, p.inputs, p.access, p.publishedInput = cut.Generation, cut.Inputs, cut.Permission, cut.Published
	q := work.store.Q(ctx)
	p.retiredEntries, err = queryMap(readRows(q.RetiredEntries(ctx, p.space)), func(r queries.RetiredEntriesRow) ([2]string, bool) {
		return [2]string{r.PageKey, r.EntryID}, true
	})
	if err != nil {
		return err
	}
	p.reviews, err = queryMap(readRows(q.PageReviews(ctx, p.space)), func(r queries.PageReviewsRow) ([2]string, review) {
		return [2]string{r.PageKey, r.EntryID}, review{r.Fingerprint, r.Decision, r.Reason}
	})
	return err
}

func (p *publicationPlan) commitFence(ctx context.Context, db domain.Statements) error {
	n, err := ops.SpaceID(p.space).ActiveRun(p.runID).Generation(p.generation).
		InputGeneration(p.inputs).PermissionEpoch(p.access).CommitGeneration(ctx, db.Q(ctx))
	if err != nil {
		return err
	}
	if n != 1 {
		return invalid("编译期间原稿、权限或反馈已有变化，请重试")
	}
	return nil
}

// Feedback is bound to the observed quotation. It grants no authority.
func fingerprint(e *entry) string {
	copy := *e
	copy.Text = quotedText(e)
	copy.Quality, copy.ReviewNote, copy.Facts = "", "", nil
	return digestJSON(copy)
}
func (r review) apply(e *entry) {
	if e.Quality == "conflict" {
		return
	}
	e.Quality, e.ReviewNote = "quoted", ""
	if r.decision == "questioned" && r.fingerprint == fingerprint(e) {
		e.Quality, e.ReviewNote = "questioned", r.reason
	}
}

func (work *Workspace) ReviewEntry(ctx context.Context, req *wiki.ReviewEntryRequest) (*wiki.ReviewEntryResponse, error) {
	if req.Decision != "questioned" && req.Decision != "clear" {
		return nil, invalid("可以标记疑问或清除反馈。确定值必须由来源声明提供")
	}
	if strings.TrimSpace(req.Reason) == "" {
		return nil, invalid("请填写疑问或处理说明")
	}
	result := &wiki.ReviewEntryResponse{}
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		current, err := work.ReadPublishedPage(ctx, &wiki.ReadPublishedPageRequest{SpaceId: req.SpaceId, PageKey: req.PageKey})
		if err != nil {
			return err
		}
		if current.Version != req.PageVersion {
			return errors.Conflict("VERSION", "页面已更新，请核对最新证据")
		}
		if current.Archived || current.Quality != "current" {
			return invalid("请先解决原稿冲突或等待刷新完成")
		}
		e, ok := lo.Find(current.Entries, func(e *entry) bool { return e.Id == req.EntryId })
		if !ok {
			return domain.ErrWikiPageNotFound
		}
		if err := work.recordReview(ctx, req, e); err != nil {
			return err
		}
		result.Quality = e.Quality
		return work.saveReview(ctx, current)
	})
	return result, err
}
func (work *Workspace) recordReview(ctx context.Context, req *wiki.ReviewEntryRequest, e *entry) error {
	if e.Quality == "conflict" {
		return invalid("请先在原稿中核实并消解矛盾")
	}
	refs := append([]string{}, e.Evidence...)
	for _, row := range e.Scopes {
		refs = append(refs, row.ContextEvidence...)
	}
	for _, ref := range refs {
		id, cursor, _ := splitRef(ref)
		current, err := work.Read(ctx, req.SpaceId, id, "")
		if err != nil {
			return err
		}
		if current.Cursor != cursor {
			return invalid("证据已变动，请先刷新")
		}
	}
	email := User(ctx).Email
	r := review{fingerprint(e), req.Decision, strings.TrimSpace(req.Reason)}
	if req.Decision == "clear" {
		r = review{}
		if err := ops.SpaceID(req.SpaceId).PageKey(req.PageKey).InvalidReview(ctx, work.store.Q(ctx), e.Id); err != nil {
			return err
		}
	} else if err := ops.SpaceID(req.SpaceId).PageKey(req.PageKey).
		Author(email).Decision(r.decision).EntryID(e.Id).
		Fingerprint(r.fingerprint).Reason(r.reason).
		WriteReview(ctx, work.store.Q(ctx)); err != nil {
		return err
	}
	r.apply(e)
	return work.store.Log(ctx, req.SpaceId, email, "review."+req.Decision, req.PageKey+"#"+e.Id)
}
func (work *Workspace) saveReview(ctx context.Context, current *wiki.WikiPage) error {
	schema, err := publishedDefinitions(ctx, work.store, current.SpaceId)
	if err != nil {
		return err
	}
	page, err := work.Page(ctx, uuidFrom(current.Id))
	if err != nil {
		return err
	}
	for _, e := range current.Entries {
		e.Facts = nil
	}
	page.Entries, err = json.Marshal(current.Entries)
	if err != nil {
		return err
	}
	if err := work.updateProjection(ctx, page, current.Entries, schema[current.SchemaId]); err != nil {
		return err
	}
	return work.store.Q(ctx).InvalidateInput(ctx, current.SpaceId)
}

func (work *Workspace) updateProjection(ctx context.Context, page *domain.WikiPage, entries []*entry, schema *blueprint) error {
	saved, err := work.pages.UpdateWikiPage(ctx, page)
	if err != nil {
		return err
	}
	if err = indexPage(ctx, work.store, saved, entries, schema); err != nil {
		return err
	}
	q := work.store.Q(ctx)
	id := ops.PageID(saved.ID.String())
	if err := id.RefreshRoutes(ctx, q, saved.Version); err != nil {
		return err
	}
	return id.RefreshPointers(ctx, q, saved.Version)
}
