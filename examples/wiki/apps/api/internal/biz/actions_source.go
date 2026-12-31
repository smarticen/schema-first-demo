package biz

import (
	"context"

	sourcev1 "example.com/wiki/internal/domain/contracts/source"
)

func (work *Workspace) SyncSource(ctx context.Context, req *sourcev1.SyncSourceRequest) (*sourcev1.SyncSourceResponse, error) {
	snap, count, err := work.Sync(ctx, req.Id, req.FullSync)
	return &sourcev1.SyncSourceResponse{SyncCursor: snap.Cursor, SyncedCount: count}, err
}
