package biz

import (
	"context"
	"slices"
	"strings"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/samber/lo"

	"example.com/wiki/internal/domain"
)

// A superseded observation and a lost grant both hide a page. Only a
// confirmed replacement allows a scope comparison, never an identity
// migration or a public listing. Check all affected rows before returning
// a diagnostic, including a mixed page with independently readable entries.
func (work *Workspace) confirmScopeInputs(ctx context.Context, p *publicationPlan, target string) error {
	changes, err := deliveryChanges(ctx, work.store, p.space)
	if err != nil {
		return err
	}
	hidden := lo.Count(p.schema.pages[target], "")
	for key, state := range changes {
		page := p.old[key]
		if page == nil || page.Archived || page.SchemaId != target {
			continue
		}
		if state.denied {
			return invalid(unresolvedPreview)
		}
		if err := work.confirmScopePage(ctx, p, page); err != nil {
			return err
		}
		if state.hidden {
			hidden--
		}
	}
	if hidden != 0 {
		return invalid(unresolvedPreview)
	}
	return nil
}

func (work *Workspace) confirmScopePage(ctx context.Context, p *publicationPlan, page *domain.WikiPage) error {
	c, err := pageCandidate(page)
	if err != nil {
		return err
	}
	replaced, err := lo.MapErr(c.scopeVersions(), func(ref string, _ int) (bool, error) {
		return work.confirmScopeVersion(ctx, p, ref)
	})
	if errors.IsNotFound(err) || errors.IsForbidden(err) || err == nil && !slices.Contains(replaced, true) {
		return invalid(unresolvedPreview)
	}
	return err
}

// Match the observations in published_page_references. The field or
// context responsible for a hold may not occur in the page's own sources.
func (c *candidate) scopeVersions() []string {
	var refs []string
	c.eachReference(func(group []string) {
		refs = append(refs, group...)
	})
	return distinctVersions(refs)
}

func (work *Workspace) confirmScopeVersion(ctx context.Context, p *publicationPlan, ref string) (bool, error) {
	if prior, ok := p.history[ref]; ok {
		return prior.Cursor != prior.Latest, nil
	}
	id, cursor, _ := strings.Cut(ref, "@")
	if id == "" || cursor == "" {
		return false, invalid(unresolvedPreview)
	}
	prior, err := work.Read(ctx, p.space, id, cursor)
	if err != nil {
		return false, err
	}
	head, err := work.Read(ctx, p.space, id, "")
	if err != nil {
		return false, err
	}
	if head.Cursor == "" || head.Cursor != head.Latest || head.Cursor != prior.Latest {
		return false, invalid(unresolvedPreview)
	}
	p.history[ref], p.history[id+"@"+head.Cursor] = prior, head
	return prior.Cursor != head.Cursor, nil
}
