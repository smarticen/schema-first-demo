package biz

import (
	"context"
	"errors"

	"example.com/wiki/internal/domain"
)

// Each mount has its own vector. Keys and evidence references stay local.
type embeddingWindow struct {
	vectors [][]float64
}

func (w *embeddingWindow) encode(ctx context.Context, work *Workspace, space, token string, e *encoder, batch []pendingSample) error {
	type mount struct {
		row int
		ref string
	}
	var jobs []mount
	for i := range batch {
		refs := batch[i].Entry.MediaRefs
		if len(refs) == 0 {
			jobs = append(jobs, mount{row: i})
		} else if len(refs) > 1 {
			batch[i].mounts = make(map[string][]float64, len(refs))
		}
		for _, ref := range refs {
			jobs = append(jobs, mount{i, ref})
		}
	}
	return domain.BatchEmbeddings(ctx, jobs, func(m mount) (sample, error) {
		row := &batch[m.row]
		text := row.Title + "\n" + row.Entry.Text
		if len(row.Entry.MediaRefs) == 0 {
			return sample{Text: text}, nil
		}
		return work.evidenceFrames(ctx, space, m.ref, text)
	}, func(inputs []sample) ([][]float64, error) {
		if err := work.unchanged(ctx, space, token); err != nil {
			return nil, err
		}
		child, cancel := context.WithTimeout(ctx, e.batchTimeout)
		defer cancel()
		return e.Embed(child, domain.EmbeddingDocument, inputs)
	}, func(m mount, v []float64, frames int) error {
		if saved := batch[m.row].mounts; saved != nil {
			saved[m.ref] = v
		}
		return w.pool(m.row, v, frames)
	})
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
