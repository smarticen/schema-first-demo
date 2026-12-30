package biz

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/go-kratos/kratos/v3/errors"
)

// The publication cursor also changes when a document is renamed, tagged
// or resynchronized. Only the selected text and its actual condition are
// relevant to continuity. Compare each axis separately: correcting one
// condition is not evidence for a different condition in the same row.
type scopeCell struct {
	state string
	value string
}
type scopeStatement struct {
	paragraph string
	cell      scopeCell
}
type scopeObservation struct {
	source Snapshot
	rows   map[string][]*scope
}
type scopeEvidence struct {
	before, after scopeObservation
}

func observeScope(s Snapshot) (scopeObservation, error) {
	rows, err := declaredScopes(s)
	if err != nil {
		return scopeObservation{}, err
	}
	return scopeObservation{s, rows}, nil
}

// Use only the already authorized snapshot for this exact route. No
// fallback to a similarly named source or to a different classification.
func (p *publicationPlan) scopeEvidence(s Snapshot, pub Publication) (scopeEvidence, error) {
	now, err := observeScope(s)
	if err != nil {
		return scopeEvidence{}, err
	}
	if pub.Cursor == s.Cursor {
		return scopeEvidence{now, now}, nil
	}
	prior := p.history[s.ID+"@"+pub.Cursor]
	if prior.ID != s.ID || prior.Cursor != pub.Cursor || prior.Space != s.Space {
		return scopeEvidence{}, invalid("缺少上次发布的适用条件依据，请核对原稿后重试")
	}
	parts, err := prior.routes()
	if err != nil {
		return scopeEvidence{}, err
	}
	for _, part := range parts {
		if part.pointer() == p.scopePointer(s) {
			old, err := observeScope(part)
			return scopeEvidence{old, now}, err
		}
	}
	return scopeEvidence{}, invalid("无法对应原来的归类，请先核对原稿")
}

func conditionCell(row *scope, key string) scopeCell {
	switch {
	case key == "":
		if row.Subject != "" {
			return scopeCell{"exact", row.Subject}
		}
	case slices.Contains(row.Unknown, key):
		return scopeCell{state: "unknown"}
	case slices.Contains(row.Unrestricted, key):
		return scopeCell{state: "unrestricted"}
	default:
		if value, ok := row.Values[key]; ok {
			return scopeCell{"exact", value}
		}
	}
	return scopeCell{}
}

// Project one column only. Parent alternatives can retain an obligation
// but never establish coverage. The regular resolver separately enforces
// whole tuples, the actual relation and the current value domain.
func effectiveCells(parent map[scopeCell]bool, rows []*scope, key string) map[scopeCell]bool {
	if len(rows) == 0 {
		return parent
	}
	result := map[scopeCell]bool{}
	inherit := false
	for _, row := range rows {
		cell := conditionCell(row, key)
		if cell.state == "" {
			inherit = true
		} else {
			result[cell] = true
		}
	}
	if inherit {
		maps.Copy(result, parent)
	}
	return result
}

func (obs scopeObservation) statements(key string) map[scopeStatement]bool {
	out := map[scopeStatement]bool{}
	all := effectiveCells(map[scopeCell]bool{{}: true}, obs.rows["*"], key)
	for index, body := range paragraphs(obs.source.Content) {
		anchor := "p" + strconv.Itoa(index+1)
		if !obs.source.selected(anchor) {
			continue
		}
		for cell := range effectiveCells(all, obs.rows[anchor], key) {
			out[scopeStatement{strings.TrimSpace(body), cell}] = true
		}
	}
	return out
}

func (e scopeEvidence) retained(key string) map[scopeCell]bool {
	values := map[scopeCell]bool{}
	before := e.before.statements(key)
	for statement := range e.after.statements(key) {
		if before[statement] {
			values[statement.cell] = true
		}
	}
	return values
}

// Newer revisions are read through the same scoped workspace API as all
// preview inputs. A removed classification is handled by the normal
// publication/retirement rules. A changed cursor alone is not a waiver.
func (work *Workspace) previewScopeLayout(ctx context.Context, p *publicationPlan, part Snapshot, next *blueprint) error {
	if next == nil {
		return nil
	}
	if part.Latest == "" || part.Latest == part.Cursor {
		return p.checkScopeLayout(part, next)
	}
	parts, err := work.mergeInputs(ctx, p, part.ID+"@"+part.Latest)
	if err != nil {
		return err
	}
	return p.describeScopeError(part, p.checkProjectedScopes(part, parts, next))
}

// An old page title is no longer a directory label. Direct the editor to
// the readable current original instead, including after a rename.
func (p *publicationPlan) describeScopeError(part Snapshot, err error) error {
	if err == nil {
		return nil
	}
	head := p.history[part.ID+"@"+part.Latest]
	reason := errors.FromError(err)
	if head.Name == "" || head.Cursor != head.Latest || reason.Reason != "INVALID_INPUT" {
		return err
	}
	return invalid("请核对原稿「" + head.Name + "」。" + reason.Message)
}

func (p *publicationPlan) checkProjectedScopes(part Snapshot, parts []Snapshot, next *blueprint) error {
	if err := p.projectPlacements(part, parts, next); err != nil {
		return err
	}
	for _, current := range parts {
		if p.scopePointer(current) != part.pointer() || current.Attributes["@targets"] == "[]" {
			continue
		}
		id := current.Attributes["schema_id"]
		if id == "" || id == part.Attributes["schema_id"] || id == next.Id || p.mergedInto(id, next.Id) {
			return p.checkScopeLayout(current, next)
		}
	}
	return nil
}
