package biz

import (
	"context"
	"slices"
	"strings"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	retrieve "example.com/wiki/internal/biz/contracts/retrieval"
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

func (work *Workspace) SearchKnowledge(ctx context.Context, req *retrieve.SearchKnowledgeRequest) (*retrieve.SearchKnowledgeResponse, error) {
	limit := searchLimit(int(req.TopK))
	if limit == 0 {
		return nil, gen.ErrWikiPageInvalidArgument
	}
	if err := work.check(ctx, req.SpaceId); err != nil {
		return nil, err
	}
	q, err := newSearch(work.store, req)
	if err != nil {
		return nil, err
	}
	// Run the encoder before opening the read transaction. Recheck access and
	// the input asset against the same database snapshot used to rank candidates.
	if req.Fact != nil && strings.TrimSpace(req.Query) == "" && req.ImageData == "" && req.ImageAssetId == "" {
		q.mode = "fact"
	} else if err = work.prepareEmbedding(ctx, q); err != nil {
		return nil, err
	}
	var result *retrieve.SearchKnowledgeResponse
	err = work.withSpaceGrant(ctx, req.SpaceId, func(ctx context.Context) error {
		if err := q.retrieve(ctx, work); err != nil {
			return err
		}
		decision, err := work.searchFact(ctx, q)
		if err != nil {
			return err
		}
		q.restrictToDecision(decision)
		q.score()
		result = q.selectHits(limit)
		result.Decision = decision
		if err := work.hydrate(ctx, q, result); err != nil {
			return err
		}
		return q.attachDecision(result)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (work *Workspace) hydrate(ctx context.Context, q *searchSet, result *retrieve.SearchKnowledgeResponse) error {
	for _, h := range slices.Concat(result.WikiHits, result.RawHits) {
		if h.PageKey != "" {
			links, err := ops.SpaceID(q.req.SpaceId).LinksForHit(ctx, work.store.Q(ctx), h.PageKey)
			if err != nil {
				return err
			}
			for _, key := range links {
				h.LinkedPages = uniqueAppend(h.LinkedPages, key)
			}
		}
		if snap, err := work.Read(ctx, q.req.SpaceId, h.SourceId, h.Version); err == nil {
			h.Locator = snap.location(h.Anchor)
		} else {
			return err
		}
		for _, ref := range h.CitationIds {
			key, anchor, _ := strings.Cut(ref, "#")
			source := q.sources[key]
			source.Anchors = uniqueAppend(source.Anchors, anchor)
			result.ResolvedSources[key] = source
		}
		if err := work.hydrateAssets(ctx, q.req.SpaceId, h, result.ResolvedAssets); err != nil {
			return err
		}
	}
	return nil
}

func (work *Workspace) hydrateAssets(ctx context.Context, space string, h *retrieve.SearchHit, assets map[string]*retrieve.GetRawAssetResponse) error {
	for _, ref := range h.AssetIds {
		key, _, _ := strings.Cut(ref, "#")
		id, version, anchor := splitRef(ref)
		if !slices.Contains(h.CitationIds, mediaEvidence(ref)) {
			return gen.ErrSourceNotFound
		}
		asset := assets[key]
		if asset == nil {
			var err error
			asset, err = work.GetRawAsset(ctx, &retrieve.GetRawAssetRequest{SpaceId: space, AssetId: id, Version: version})
			if err != nil {
				return err
			}
		}
		if asset.AssetId != id || asset.Version != version || asset.Anchor != anchor {
			return gen.ErrSourceNotFound
		}
		assets[key] = asset
	}
	return nil
}

func (work *Workspace) GetRawAsset(ctx context.Context, req *retrieve.GetRawAssetRequest) (*retrieve.GetRawAssetResponse, error) {
	snap, err := work.asset(ctx, req.SpaceId, req.AssetId, req.Version)
	if err != nil {
		return nil, err
	}
	if snap.Asset == "" {
		return nil, gen.ErrSourceNotFound
	}
	animated, err := snap.Animated()
	if err != nil {
		return nil, err
	}
	return &retrieve.GetRawAssetResponse{AssetId: snap.ID, MimeType: snap.MediaType(), SignedUrl: SignedLink(req.SpaceId, snap, "asset"),
		PosterUrl: SignedLink(req.SpaceId, snap, "poster"), Version: snap.Cursor, IsAnimated: animated, Anchor: mediaAnchor(snap), Caption: snap.caption()}, nil
}

func (work *Workspace) citations(ctx context.Context, space string, s Snapshot) ([]string, error) {
	return ops.SpaceID(space).SourceID(s.ID).SourceBacklinks(ctx, work.store.Q(ctx), s.Cursor)
}
func (work *Workspace) GetRawFile(ctx context.Context, req *retrieve.GetRawFileRequest) (*retrieve.GetRawFileResponse, error) {
	snap, err := work.Read(ctx, req.SpaceId, req.FileId, req.Version)
	if err != nil {
		return nil, err
	}
	refs, err := work.citations(ctx, req.SpaceId, snap)
	if err != nil {
		return nil, err
	}
	f, err := work.file(ctx, snap)
	if err != nil {
		return nil, err
	}
	return &retrieve.GetRawFileResponse{FileId: snap.ID, Filename: f.name, MimeType: f.mime, OriginUrl: snap.Origin,
		Version: snap.Cursor, Locations: fileLocations(snap, f.mime), Sha256: f.digest, Size: f.size,
		DownloadUrl: SignedLink(req.SpaceId, snap, "file"), LatestVersion: snap.Latest, Title: snap.Name, CitedBy: refs}, nil
}
func (work *Workspace) ReadRawSource(ctx context.Context, req *retrieve.ReadRawSourceRequest) (*retrieve.ReadRawSourceResponse, error) {
	snap, err := work.Read(ctx, req.SpaceId, req.SourceId, req.Version)
	if err != nil {
		return nil, err
	}
	content, err := snap.Section(req.Anchor)
	if err != nil {
		return nil, err
	}
	refs, err := work.citations(ctx, req.SpaceId, snap)
	if err != nil {
		return nil, err
	}
	locator, ids := snap.location(req.Anchor), snap.mediaRefs(req.Anchor)
	if locator == "" && req.Anchor != "" && len(snap.Locations) > 0 {
		if text, media := snap.locate(req.Anchor); text != "" {
			locator, ids = req.Anchor, media
		}
	}
	return &retrieve.ReadRawSourceResponse{SourceId: snap.ID, Version: snap.Cursor, Anchor: req.Anchor, Content: content, Locator: locator, MediaIds: ids,
		OriginUrl: snap.Origin, LatestVersion: snap.Latest, Title: snap.Name, CitedBy: refs}, nil
}
