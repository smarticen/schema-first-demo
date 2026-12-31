package biz

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/go-kratos/kratos/v3/errors"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
)

// Alias edits can collapse two topics or silently retarget an incoming
// association even without a change of type. Validate the complete destination.
func (e *evolution) rekeys(target *blueprint) bool {
	if target == nil {
		return false
	}
	before := e.published[target.Id]
	return before != nil && identityChanges(before.InstanceList, target.InstanceList)
}

func (p *publicationPlan) checksIdentity(from, to string) bool {
	if from != to {
		return p.mergedInto(from, to)
	}
	return p.schema.rekeys(p.schema.queued[to])
}
func (e *evolution) mergePlan(next *blueprint, r retirement) (*publicationPlan, *blueprint) {
	target := next
	if r.strategy == "merge" {
		target = e.queued[r.target]
	}
	if target == nil {
		return nil, nil
	}
	staged := *e
	staged.retired = lo.PickBy(e.retired, func(id string, move retirement) bool {
		return move.strategy == "merge" && move.target == target.Id && e.published[id] != nil
	})
	if r.strategy == "merge" {
		staged.retired[next.Id] = r
	}
	if len(staged.retired) == 0 && !e.rekeys(target) && !scopeLayoutChanged(e.published[target.Id], target) {
		return nil, nil
	}
	staged.queued = maps.Clone(e.queued)
	staged.queued[target.Id] = target
	for id := range staged.retired {
		delete(staged.queued, id)
	}
	return planFor(next.SpaceId, &staged), target
}

func (work *Workspace) checkMerge(ctx context.Context, e *evolution, next *blueprint, r retirement, report *meta.SchemaChange) error {
	if r.strategy != "" && r.strategy != "merge" {
		return nil
	}
	p, target := e.mergePlan(next, r)
	if p == nil {
		return nil
	}
	err := work.previewInputs(ctx, p, target)
	if err == nil {
		err = p.loadRegistry(ctx, work)
	}
	if err == nil {
		err = work.previewMergedTopics(ctx, p, target)
	}
	if err != nil {
		reason := errors.FromError(err)
		if reason.Reason != "INVALID_INPUT" {
			return err
		}
		report.BlockedBy = append(report.BlockedBy, reason.Message)
	}
	return nil
}

const unresolvedPreview = "涉及的来源尚未完成核对，请同步后重试"

func (work *Workspace) previewInputs(ctx context.Context, p *publicationPlan, target *blueprint) error {
	conditions := len(p.schema.retired) == 0 && !p.schema.rekeys(target) && scopeLayoutChanged(p.schema.published[target.Id], target)
	if !conditions && p.awaitingMergeSources(target.Id) {
		return invalid(unresolvedPreview)
	}
	if err := p.loadPrevious(ctx, work); err != nil {
		return err
	}
	if conditions {
		return work.confirmScopeInputs(ctx, p, target.Id)
	}
	return nil
}

// Even an error such as a missing required field can contain the old
// page title. Do not resolve hidden pages into preview candidates.
func (p *publicationPlan) awaitingMergeSources(target string) bool {
	affected := p.incomingEvidence(target)
	for id, keys := range p.schema.pages {
		if (id == target || p.mergedInto(id, target) || len(affected.consumers[id]) != 0) && slices.Contains(keys, "") {
			return true
		}
	}
	return false
}

// Reuse publication grouping, stable address reservation and topic inheritance.
// Explicit equal business identities conflict, identical display titles alone
// do not. No preview writes the registry or turns a draft into evidence.
func (work *Workspace) previewMergedTopics(ctx context.Context, p *publicationPlan, target *blueprint) error {
	old := p.schema.published[target.Id]
	inputs := p.incomingEvidence(target.Id)
	reclassify := old != nil && (p.schema.rekeys(target) || len(inputs.consumers) > 0)
	for _, key := range slices.Sorted(maps.Keys(p.old)) {
		page := p.old[key]
		if page.Archived || !p.mergedInto(page.SchemaId, target.Id) && (!reclassify || page.SchemaId != target.Id) {
			continue
		}
		if err := work.mergePage(ctx, p, target, page, inputs.choices[page.SchemaId]); err != nil {
			return err
		}
	}
	if err := p.checkMergedIdentities(); err != nil {
		return err
	}
	return work.previewIncoming(ctx, p, target, inputs.consumers)
}

func (p *publicationPlan) checkMergedIdentities() error {
	p.reserveAddresses()
	p.preserve()
	if p.first != nil {
		return p.first
	}
	return p.planTopics()
}

func (work *Workspace) mergeInputs(ctx context.Context, p *publicationPlan, ref string) ([]Snapshot, error) {
	snap, ok := p.history[ref]
	if !ok {
		id, cursor, _ := strings.Cut(ref, "@")
		read, err := work.Read(ctx, p.space, id, cursor)
		if err != nil {
			return nil, err
		}
		snap = read
		p.history[ref] = read
	}
	return snap.routes()
}

// Only the original route that actually produced this page can contribute.
// Another classification in the same document cannot fill a required field.
func (work *Workspace) visitMergeInputs(ctx context.Context, p *publicationPlan, page *domain.WikiPage, missing string, visit func(inputDocument) error) error {
	matched := false
	for _, ref := range distinctVersions(page.SourceRefs) {
		parts, err := work.mergeInputs(ctx, p, ref)
		if err != nil {
			return err
		}
		for _, part := range parts {
			pub := p.pointers[part.pointer()]
			if pub.ID != page.ID.String() || pub.Cursor != part.Cursor {
				continue
			}
			if err := visit(inputDocument{snap: part, previous: pub}); err != nil {
				return err
			}
			matched = true
		}
	}
	if !matched && missing != "" {
		return invalid(missing)
	}
	return nil
}

func (work *Workspace) mergePage(ctx context.Context, p *publicationPlan, target *blueprint, page *domain.WikiPage, choices map[string]*property) error {
	attrs := map[string]string{}
	err := work.visitMergeInputs(ctx, p, page, "没有可重编证据 "+page.Title, func(doc inputDocument) error {
		if err := p.group(target, doc); err != nil {
			return err
		}
		values, err := p.attributeInput(target, doc.snap, nil)
		if err != nil {
			return err
		}
		includeMergeFields(attrs, values)
		return nil
	})
	if err != nil {
		return err
	}
	if err := verifyMergeChoices(page, attrs, choices); err != nil {
		return err
	}
	return requiredMergeFields(target, page.Title, attrs)
}

func requiredMergeFields(target *blueprint, title string, attrs map[string]string) error {
	for _, field := range target.Properties {
		if field.Required && strings.TrimSpace(attrs[field.Key]) == "" {
			return invalid(title + " 缺少目标必填属性 " + field.Label)
		}
	}
	return nil
}
