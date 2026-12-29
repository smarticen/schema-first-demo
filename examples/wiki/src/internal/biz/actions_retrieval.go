package biz

import (
	"context"
	"sort"
	"strings"

	gen "example.com/wiki/internal/biz"
	retrievalv1 "example.com/wiki/internal/biz/contracts/retrieval"
)

// Zero in a request selects the default. A zero result rejects an invalid limit.
func searchLimit(requested int) int {
	if requested == 0 {
		return 10
	}
	if requested < 1 || requested > 100 {
		return 0
	}
	return requested
}

func (work *Workspace) SearchKnowledge(ctx context.Context, req *retrievalv1.SearchKnowledgeRequest) (*retrievalv1.SearchKnowledgeResponse, error) {
	vector, err := work.vector(ctx, req)
	if err != nil {
		return nil, err
	}
	query := req.Query
	if query == "" && len(vector) > 0 {
		query = "sources/"
	}
	pages, err := work.queryPages(ctx, req.SpaceId, query, 100)
	if err != nil {
		return nil, err
	}
	result := &retrievalv1.SearchKnowledgeResponse{}
	limit := searchLimit(int(req.TopK))
	if limit == 0 {
		return nil, gen.ErrWikiPageInvalidArgument
	}
	for _, page := range pages {
		hit, err := work.hit(ctx, req, page, vector)
		if err != nil {
			return nil, err
		}
		if hit != nil {
			result.Hits = append(result.Hits, hit)
		}

	}
	sort.SliceStable(result.Hits, func(first, second int) bool { return result.Hits[first].Score > result.Hits[second].Score })
	result.Hits = result.Hits[:min(limit, len(result.Hits))]
	return result, nil
}
func (work *Workspace) hit(ctx context.Context, req *retrievalv1.SearchKnowledgeRequest, page *gen.WikiPage, vector []float64) (*retrievalv1.SearchHit, error) {
	hit := &retrievalv1.SearchHit{PageKey: page.PageKey, Title: page.Title, Snippet: page.Summary, Score: 1}
	if strings.HasPrefix(page.PageKey, "sources/") && len(page.SourceRefs) > 0 {
		id, cursor, _ := strings.Cut(page.SourceRefs[0], "@")
		cursor, _, _ = strings.Cut(cursor, "#")
		snap, err := work.Read(ctx, req.SpaceId, id, cursor)
		if err == gen.ErrSourceNotFound {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		hit.ProductVersion = snap.Product
		if len(vector) > 0 {
			candidate, err := snap.Vector()
			if err != nil {
				return nil, nil
			}
			hit.Score = Similarity(vector, candidate)
			if hit.Score < 0.75 {
				return nil, nil
			}
		}
	} else if len(vector) > 0 {
		return nil, nil
	}
	if req.ProductVersion != "" && hit.ProductVersion != req.ProductVersion {
		return nil, nil
	}
	fillSnippet(hit, page, req.Query)
	return hit, nil
}
func fillSnippet(hit *retrievalv1.SearchHit, page *gen.WikiPage, query string) {
	for _, line := range strings.Split(page.MarkdownBody, "\n") {
		if strings.HasPrefix(line, "#") {
			hit.Anchor = strings.TrimLeft(line, "# ")
		}
		if strings.Contains(strings.ToLower(line), strings.ToLower(query)) {
			hit.Snippet = line
			break
		}
	}
}
func (work *Workspace) vector(ctx context.Context, req *retrievalv1.SearchKnowledgeRequest) ([]float64, error) {
	if req.ImageData != "" {
		return (Snapshot{Asset: req.ImageData}).Vector()
	}
	if req.ImageAssetId == "" {
		return nil, nil
	}
	snap, err := work.Read(ctx, req.SpaceId, req.ImageAssetId, "")
	if err != nil {
		return nil, err
	}
	return snap.Vector()
}
func (work *Workspace) GetRawAsset(ctx context.Context, req *retrievalv1.GetRawAssetRequest) (*retrievalv1.GetRawAssetResponse, error) {
	snap, err := work.Read(ctx, req.SpaceId, req.AssetId, "")
	if err != nil {
		return nil, err
	}
	if snap.Asset == "" {
		return nil, gen.ErrSourceNotFound
	}
	return &retrievalv1.GetRawAssetResponse{AssetId: snap.ID, MimeType: snap.MediaType(), SignedUrl: SignedLink(req.SpaceId, snap, "asset"), ProductVersion: snap.Product}, nil
}
func (work *Workspace) GetRawFile(ctx context.Context, req *retrievalv1.GetRawFileRequest) (*retrievalv1.GetRawFileResponse, error) {
	snap, err := work.Read(ctx, req.SpaceId, req.FileId, req.Version)
	if err != nil {
		return nil, err
	}
	return &retrievalv1.GetRawFileResponse{FileId: snap.ID, Filename: snap.ID + ".md", MimeType: "text/markdown", OriginUrl: snap.Origin, DownloadUrl: SignedLink(req.SpaceId, snap, "file")}, nil
}
func (work *Workspace) ReadRawSource(ctx context.Context, req *retrievalv1.ReadRawSourceRequest) (*retrievalv1.ReadRawSourceResponse, error) {
	snap, err := work.Read(ctx, req.SpaceId, req.SourceId, req.Version)
	if err != nil {
		return nil, err
	}
	content, err := snap.Section(req.Anchor)
	if err != nil {
		return nil, err
	}
	return &retrievalv1.ReadRawSourceResponse{SourceId: snap.ID, Version: snap.Cursor, Anchor: req.Anchor, Content: content, OriginUrl: snap.Origin}, nil
}
