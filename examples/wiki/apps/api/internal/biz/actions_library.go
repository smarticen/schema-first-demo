package biz

import (
	"context"

	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/wikirules"
)

// Use the same projection for a listing and for comparison inside the write transaction.
func (item LibraryItem) listing() *wiki.LibraryItem {
	entry := &wiki.LibraryItem{
		Id: item.ID, Title: item.Title, Kind: item.Kind, Parent: item.Parent,
		Updated: item.Updated, Author: item.Author, Version: item.Version, MimeType: item.MimeType, IsMine: item.IsMine,
	}
	entry.Etag = digestJSON(wikirules.DirectoryVersion(entry))
	return entry
}

func (work *Workspace) ListLibrary(ctx context.Context, req *wiki.ListLibraryRequest) (*wiki.ListLibraryResponse, error) {
	items, err := work.Library(ctx, req.SpaceId)
	reply := &wiki.ListLibraryResponse{}
	for _, item := range items {
		reply.Items = append(reply.Items, item.listing())
	}
	return reply, err
}
func (work *Workspace) SaveLibraryItem(ctx context.Context, req *wiki.SaveLibraryItemRequest) (*wiki.SaveLibraryItemResponse, error) {
	item := req.Item
	if item == nil {
		return nil, invalid("缺少文档")
	}
	id, err := work.saveItem(ctx, req.SpaceId, LibraryItem{ID: item.Id, Parent: item.Parent, Kind: item.Kind, Title: item.Title, etag: item.Etag}, req.Remove, req.Initial, work.requireEditor)
	return &wiki.SaveLibraryItemResponse{Id: id}, err
}
func (work *Workspace) SyncDocument(ctx context.Context, req *wiki.SyncDocumentRequest) (*wiki.SyncDocumentResponse, error) {
	if err := boundRoom(ctx, req.SpaceId, req.Id); err != nil {
		return nil, err
	}
	peer := req.Peer
	if peer == nil {
		peer = &wiki.Collaborator{}
	}
	change := Mutation{
		ID: req.Id, Space: req.SpaceId, Payload: req.Payload, Key: req.Mutation, After: req.After,
		Peer: Presence{Client: peer.Client, Author: User(ctx).Name, Focus: peer.Focus}, currentOnly: true,
	}
	batch, err := work.applyChanges(ctx, change, work.requireEditor)
	return &batch, err
}
func (work *Workspace) SpaceGraph(ctx context.Context, req *wiki.SpaceGraphRequest) (*wiki.SpaceGraphResponse, error) {
	if !legacyGraph(req) {
		return work.graphWindow(ctx, req)
	}
	edges, err := work.GraphEdges(ctx, req.SpaceId)
	reply := &wiki.SpaceGraphResponse{}
	for _, edge := range edges {
		reply.Edges = append(reply.Edges, &wiki.PageEdge{FromPageKey: edge.From, ToPageKey: edge.To, Relation: edge.Kind})
	}
	return reply, err
}
