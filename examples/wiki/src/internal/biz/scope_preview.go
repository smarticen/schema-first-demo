package biz

import (
	"context"
	"slices"
	"strings"

	"github.com/go-kratos/kratos/v3/errors"

	gen "example.com/wiki/internal/biz"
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
	hidden := len(p.schema.pages[target]) - len(p.schema.visiblePageKeys(target))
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

func (work *Workspace) confirmScopePage(ctx context.Context, p *publicationPlan, page *gen.WikiPage) error {
	c, err := pageCandidate(page)
	if err != nil {
		return err
	}
	changed := false
	for _, ref := range c.scopeVersions() {
		replaced, err := work.confirmScopeVersion(ctx, p, ref)
		if errors.IsNotFound(err) || errors.IsForbidden(err) {
			return invalid(unresolvedPreview)
		}
		if err != nil {
			return err
		}
		changed = changed || replaced
	}
	if !changed {
		return invalid(unresolvedPreview)
	}
	return nil
}

// Match the observations in published_page_references. The field or
// context responsible for a hold may not occur in the page's own sources.
func (c *candidate) scopeVersions() []string {
	refs := slices.Clone(c.page.SourceRefs)
	for _, e := range c.entries {
		if e == nil {
			continue
		}
		refs = append(refs, e.Evidence...)
		for _, group := range e.Support {
			if group != nil {
				refs = append(refs, group.Required...)
			}
		}
		for _, row := range e.Scopes {
			if row != nil {
				refs = append(refs, row.ContextEvidence...)
			}
		}
	}
	for _, field := range c.facts {
		if field != nil {
			refs = append(refs, field.Evidence...)
		}
	}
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
