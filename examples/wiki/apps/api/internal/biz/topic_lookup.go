package biz

import (
	"github.com/samber/lo"
	"maps"
	"slices"

	"example.com/wiki/internal/domain"
)

// Index once per immutable candidate. A map entry with a nil value is
// an ambiguous name. A declared label and an automatic title participate
// equally. Repeating an alias of the very same page is harmless.
type topicNames map[identity]*domain.WikiPage

func (n topicNames) index(page *domain.WikiPage, aliases map[string]map[string][]string) {
	if page.Archived || page.SchemaId == "" {
		return
	}
	title := normalized(page.Title)
	add := func(label string) {
		k := identity{page.SchemaId, label}
		if first, ok := n[k]; ok && first != page {
			n[k] = nil
			return
		}
		n[k] = page
	}
	add(title)
	for _, alias := range aliases[page.SchemaId][title] {
		add(alias)
	}
}

func (p *publicationPlan) namedRelation(f *property, ref string) (*candidate, error) {
	if p.names == nil {
		p.names = topicNames{}
		aliases := entityNames(p.schema.queued)
		for _, c := range p.current {
			p.names.index(c.page, aliases)
		}
	}
	page, known := p.names[identity{f.TargetType, normalized(ref)}]
	if !known {
		return nil, nil
	}
	if page == nil {
		return nil, invalid("「" + f.Label + "」中的同名对象对应不同的主题，请从目录选择明确的对象")
	}
	return p.current[page.PageKey], nil
}

func (p *publicationPlan) priorSubject(f *property, ref string) *domain.WikiPage {
	if registered, ok := p.registry[ref]; ok {
		page := p.old[registered.Key]
		if registered.Retired || page == nil || page.TopicId != ref {
			return nil
		}
		return page
	}
	if exact := p.old[ref]; exact != nil {
		return exact
	}
	if dst, ok := p.priorRedirects[ref]; ok {
		return p.old[dst]
	}
	if p.priorNames == nil {
		p.priorNames = topicNames{}
		aliases := entityNames(p.schema.published)
		for _, page := range p.old {
			p.priorNames.index(page, aliases)
		}
	}
	return p.priorNames[identity{f.TargetType, normalized(ref)}]
}

// A and B may remain the two linked topics after an alias exchange.
// A step previously scoped to A must still point at A independently.
func (p *publicationPlan) checkScopeOwners(s Snapshot, old, next *property, prior *domain.WikiPage) error {
	scopes, err := declaredScopes(s)
	if err != nil || len(scopes) == 0 {
		return err
	}
	links, err := p.scopeLinks(s, s, old, next, prior)
	if err != nil {
		return err
	}
	for _, anchor := range slices.Sorted(maps.Keys(scopes)) {
		for _, row := range scopes[anchor] {
			if row.Subject != "" && !p.keepsSubject(old, next, row.Subject, links) {
				return p.changedSubject(prior, next)
			}
		}
	}
	return nil
}

// Reusing the compiled text must not skip verification of references
// that will also be interpreted when searching the original observation.
func (p *publicationPlan) checkReusedLinks(c *candidate) error {
	if c.schema == nil {
		return nil
	}
	fields := lo.Filter(c.schema.Properties, func(f *property, _ int) bool {
		return propertyControl(f) == "relation" && p.strategies[f.TargetType] == "rebuild"
	})
	if len(fields) == 0 {
		return nil
	}
	for _, doc := range c.documents {
		if err := p.verifyIncomingLinks(doc.snap, fields); err != nil {
			return err
		}
	}
	return nil
}
