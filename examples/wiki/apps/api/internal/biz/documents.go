package biz

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"example.com/wiki/internal/domain"
)

type Edge struct{ From, To, Kind string }

func (work *Workspace) Graph(ctx context.Context, id string) (string, []Edge, error) {
	page, err := work.readWikiPage(ctx, uuidFrom(id))
	if err != nil {
		return "", nil, err
	}
	if len(page.SourceRefs) == 0 && page.Quality == "pending" {
		return "", nil, domain.ErrWikiPageNotFound
	}
	if err = work.check(ctx, page.SpaceId); err != nil {
		return "", nil, err
	}
	local, err := work.graphIncident(ctx, page.SpaceId, []string{page.PageKey})
	return page.PageKey, local, err
}
func (work *Workspace) Read(ctx context.Context, space, id, version string) (Snapshot, error) {
	if err := work.recheck(ctx, space); err != nil {
		return Snapshot{}, err
	}
	snap, err := work.store.Read(ctx, space, id, version)
	// A superseded observation can be cited explicitly by a reader who
	// still has the grant. It must never answer a request for "latest".
	if err == nil && version == "" && snap.Latest == "" {
		return Snapshot{}, domain.ErrSourceNotFound
	}
	if err == nil && version != "" {
		if err = work.checkHistoricalAccess(ctx, snap); err != nil {
			return Snapshot{}, err
		}
	}
	if err != nil || !caseMetadata(snap.Attributes) {
		return snap, err
	}
	if err = work.checkLineage(ctx, snap, version != ""); err != nil {
		return Snapshot{}, domain.ErrSourceNotFound
	}
	return snap, nil
}
func (snap Snapshot) heading(anchor string) (string, error) {
	var lines []string
	for _, line := range strings.Split(snap.Content, "\n") {
		if strings.HasPrefix(line, "#") {
			if len(lines) > 0 {
				break
			}
			if strings.TrimLeft(line, "# ") == anchor {
				lines = append(lines, line)
			}
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return "", domain.ErrSourceNotFound
	}
	return strings.Join(lines, "\n"), nil
}
func (work *Workspace) Page(ctx context.Context, id uuid.UUID) (*domain.WikiPage, error) {
	return work.pages.GetWikiPage(ctx, id)
}
