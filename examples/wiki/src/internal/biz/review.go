package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	gen "example.com/wiki/internal/biz"
	wiki "example.com/wiki/internal/biz/contracts/wiki_page"
	"github.com/go-kratos/kratos/v3/errors"
)

type review struct{ fingerprint, decision, reason string }

func (p *publicationPlan) loadFence(ctx context.Context, db gen.Statements) error {
	if err := db.One(ctx, gen.QueryCutEpochs, p.space).Scan(&p.generation, &p.inputs, &p.access, &p.publishedInput); err != nil {
		return err
	}
	err := each(ctx, db, gen.QueryRetiredEntries, func(rows *sql.Rows) error {
		var key, id string
		if err := rows.Scan(&key, &id); err != nil {
			return err
		}
		if p.retiredEntries[key] == nil {
			p.retiredEntries[key] = map[string]bool{}
		}
		p.retiredEntries[key][id] = true
		return nil
	}, p.space)
	if err != nil {
		return err
	}
	return each(ctx, db, gen.QueryPageReviews, func(rows *sql.Rows) error {
		var k [2]string
		var r review
		if err := rows.Scan(&k[0], &k[1], &r.fingerprint, &r.decision, &r.reason); err != nil {
			return err
		}
		p.reviews[k] = r
		return nil
	}, p.space)
}

func (p *publicationPlan) commitFence(ctx context.Context, db gen.Statements) error {
	result, err := db.Execute(ctx, gen.QueryCommitGeneration, p.space, p.generation, p.inputs, p.runID, p.access)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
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
	return digest(string(definitionJSON(copy)))
}
func (r review) apply(e *entry) {
	if e.Quality == "conflict" {
		return
	}
	e.Quality, e.ReviewNote = "quoted", ""
	if r.fingerprint != fingerprint(e) {
		return
	}
	if r.decision == "questioned" {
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
		for _, e := range current.Entries {
			if e.Id != req.EntryId {
				continue
			}
			if err := work.recordReview(ctx, req, e); err != nil {
				return err
			}
			result.Quality = e.Quality
			return work.saveReview(ctx, current)
		}
		return gen.ErrWikiPageNotFound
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
		if err := work.store.Write(ctx, gen.QueryInvalidReview, req.SpaceId, req.PageKey, e.Id); err != nil {
			return err
		}
	} else if err := work.store.Write(ctx, gen.QueryWriteReview, req.SpaceId, req.PageKey, e.Id, r.fingerprint, r.decision, r.reason, email); err != nil {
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
	return work.store.Write(ctx, gen.QueryInvalidateInput, current.SpaceId)
}

func (work *Workspace) updateProjection(ctx context.Context, page *gen.WikiPage, entries []*entry, schema *blueprint) error {
	saved, err := work.pages.UpdateWikiPage(ctx, page)
	if err != nil {
		return err
	}
	if err = indexPage(ctx, work.store, saved, entries, schema); err != nil {
		return err
	}
	if err = work.store.Write(ctx, gen.QueryRefreshRoutes, saved.Version, saved.ID.String()); err != nil {
		return err
	}
	return work.store.Write(ctx, gen.QueryRefreshPointers, saved.Version, saved.ID.String())
}
