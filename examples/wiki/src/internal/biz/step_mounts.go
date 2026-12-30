package biz

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// Older indexes could attach an unpositioned image to every step that
// cited its paragraph. Verify step ownership after evidence filtering
// but before fusion. Read only the distinct mounted revisions in these
// candidates. Non-media searches and page listings need no extra reads.
func (q *searchSet) guardStepMounts(ctx context.Context, work *Workspace) error {
	bySource := map[string][]*scored{}
	for _, r := range q.results {
		if len(r.hit.AssetIds) == 0 || r.hit.StepNo == 0 && !multiStep(r.hit.Snippet) {
			continue
		}
		for _, ref := range r.hit.AssetIds {
			key, _, _ := strings.Cut(mediaEvidence(ref), "#")
			bySource[key] = append(bySource[key], r)
		}
	}
	for key, rows := range bySource {
		id, version, _ := strings.Cut(key, "@")
		source, err := work.Read(ctx, q.req.SpaceId, id, version)
		if err != nil {
			return err
		}
		q.checkStepMounts(source, rows)
	}
	return nil
}

func (q *searchSet) checkStepMounts(s Snapshot, rows []*scored) {
	paras := paragraphs(s.Content)
	witnesses := map[string]mountLine{}
	for _, m := range s.Media {
		witnesses[m.ID] = mountLine{m.Anchor, m.Line}
	}
	if s.Asset != "" {
		witnesses[s.ID] = mountLine{mediaAnchor(s), 0}
	}
	seen := map[*scored]bool{}
	for _, row := range rows {
		if seen[row] {
			continue
		}
		seen[row] = true
		before := len(row.hit.AssetIds)
		row.hit.AssetIds = slices.DeleteFunc(row.hit.AssetIds, func(ref string) bool {
			id, v, a := splitRef(ref)
			if mediaSource(id) != s.ID || v != s.Cursor {
				return false
			}
			w := witnesses[id]
			return w.anchor != a || !w.owns(paras, row)
		})
		if len(row.hit.AssetIds) != before {
			row.visual, row.semantic, row.closest = 0, 0, ""
			q.rankMedia(row)
		}
	}
}

type mountLine struct {
	anchor string
	line   int
}

func (m mountLine) owns(paras []string, r *scored) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(m.anchor, "p"))
	if err != nil || n < 1 || n > len(paras) {
		return false
	}
	body := paras[n-1]
	lines := strings.Split(body, "\n")
	if r.hit.StepNo == 0 {
		return !multiStep(body) || m.line > 0 && m.line <= len(lines)
	}
	count := len(lines)
	if heading.MatchString(strings.TrimSpace(lines[0])) {
		count--
	}
	if count <= 1 {
		return true
	}
	if m.line < 1 || m.line > len(lines) {
		return false
	}
	text := strings.TrimSpace(bullet.ReplaceAllString(lines[m.line-1], ""))
	return text != "" && normalized(text) == normalized(r.hit.Snippet)
}
