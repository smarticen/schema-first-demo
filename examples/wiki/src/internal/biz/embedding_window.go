package biz

import (
	"context"
	"errors"
)

// Batch at most eight mounts. Each input combines the same step with
// exactly one image or one animation's representative frames. The entry
// also gets a pooled vector for ordinary vector retrieval.
type embeddingWindow struct {
	provider     *encoder
	batch        []pendingSample
	space, token string
	inputs       []sample
	positions    []int
	vectors      [][]float64
}

func (w *embeddingWindow) collect(ctx context.Context, work *Workspace, pos int) error {
	row := &w.batch[pos]
	text := row.Title + "\n" + row.Entry.Text
	refs := row.Entry.MediaRefs
	if len(refs) == 0 {
		return w.add(ctx, work, pos, sample{Text: text})
	}
	if len(refs) > 1 {
		row.mounts = make(map[string][]float64, len(refs))
	}
	for _, ref := range refs {
		input, err := work.evidenceFrames(ctx, w.space, ref, text)
		if err != nil {
			return err
		}
		if len(refs) > 1 {
			input.mount = ref
		}
		if err = w.add(ctx, work, pos, input); err != nil {
			return err
		}
	}
	return nil
}

func (w *embeddingWindow) add(ctx context.Context, work *Workspace, pos int, input sample) error {
	w.inputs = append(w.inputs, input)
	w.positions = append(w.positions, pos)
	if len(w.inputs) == 8 {
		return w.flush(ctx, work)
	}
	return nil
}

func (w *embeddingWindow) flush(ctx context.Context, work *Workspace) error {
	if len(w.inputs) == 0 {
		return nil
	}
	if err := work.unchanged(ctx, w.space, w.token); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, w.provider.batchTimeout)
	defer cancel()
	vectors, err := w.provider.encode(ctx, w.inputs)
	if err != nil {
		return err
	}
	for i, v := range vectors {
		if err = w.pool(w.positions[i], v, len(w.inputs[i].Images)); err != nil {
			return err
		}
		if ref := w.inputs[i].mount; ref != "" {
			w.batch[w.positions[i]].mounts[ref] = v
		}
	}
	w.positions = nil
	w.inputs = nil
	return nil
}

func (w *embeddingWindow) pool(row int, v []float64, frames int) error {
	if w.vectors[row] == nil {
		w.vectors[row] = make([]float64, len(v))
	}
	if len(v) != len(w.vectors[row]) {
		return errors.New("同一条目的向量维度不一致")
	}
	// Cosine distance is invariant to a common scale, so the weighted
	// sum and its arithmetic mean define the same point.
	for j, x := range v {
		w.vectors[row][j] += float64(max(1, frames)) * x
	}
	return nil
}
