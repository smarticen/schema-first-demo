package biz

import "context"

func (uc *RetrievalUsecase) GetRawFile(ctx context.Context, work *Workspace, space, id, version string) (Snapshot, error) {
	return work.Read(ctx, space, id, version)
}
