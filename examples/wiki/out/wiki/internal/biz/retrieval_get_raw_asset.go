package biz

import "context"

func (uc *RetrievalUsecase) GetRawAsset(ctx context.Context, work *Workspace, space, id, version string) (Snapshot, error) {
	snap, err := work.Read(ctx, space, id, version)
	if err == nil && snap.Asset == "" {
		err = ErrSourceNotFound
	}
	return snap, err
}
