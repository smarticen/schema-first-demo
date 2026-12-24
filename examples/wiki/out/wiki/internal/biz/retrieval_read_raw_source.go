package biz

import "context"

func (uc *RetrievalUsecase) ReadRawSource(ctx context.Context, work *Workspace, space, id, version, anchor string) (Snapshot, error) {
	snap, err := work.Read(ctx, space, id, version)
	if err == nil {
		snap.Content, err = snap.Section(anchor)
	}
	return snap, err
}
