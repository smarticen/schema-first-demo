package biz

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"image"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/samber/lo"
	"golang.org/x/image/draw"

	"example.com/wiki/internal/domain"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

// Off by default. Only the deployment can choose a trusted model endpoint.
// The query is encoded independently and never inserted into the index.
type encoder struct {
	domain.RetrievalEffects
	model                      string
	threshold                  float64
	queryTimeout, batchTimeout time.Duration
}
type sample = domain.EmbeddingInput
type pendingSample struct {
	id int64
	fragment
	mounts map[string][]float64
}

func retrievalTimeout(key string, fallback time.Duration) time.Duration {
	v, err := time.ParseDuration(os.Getenv(key))
	if err != nil || v <= 0 || v > 10*time.Minute {
		return fallback
	}
	return v
}

func deploymentEncoder() *encoder {
	endpoint := strings.TrimSpace(os.Getenv("WIKI_EMBED_URL"))
	model := strings.TrimSpace(os.Getenv("WIKI_EMBED_MODEL"))
	if endpoint == "" || model == "" {
		return nil
	}
	threshold, err := strconv.ParseFloat(os.Getenv("WIKI_EMBED_THRESHOLD"), 64)
	if err != nil || threshold <= 0 || threshold > 1 || math.IsNaN(threshold) {
		threshold = 0.25
	}
	handler, err := domain.NewEmbeddingHandler(nil, endpoint, model)
	if err != nil {
		return nil
	}
	// Changing the model, task prefixes or frame fusion changes the index.
	return &encoder{
		RetrievalEffects: domain.RetrievalEffects{EmbeddingHandler: handler},
		model:            "litert-lm/eg2-v1/" + model,
		threshold:        threshold,
		queryTimeout:     retrievalTimeout("WIKI_EMBED_QUERY_TIMEOUT", 10*time.Second),
		batchTimeout:     retrievalTimeout("WIKI_EMBED_BATCH_TIMEOUT", time.Minute),
	}
}

func cosine(a, b []float64) float64 {
	if len(a) != len(b) {
		return 0
	}
	var dot, aa, bb float64
	for i, x := range a {
		if math.Abs(x) > 1e10 || math.Abs(b[i]) > 1e10 {
			return 0
		}
		dot += x * b[i]
		aa += x * x
		bb += b[i] * b[i]
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return dot / math.Sqrt(aa*bb)
}

// A bounded model input is a transient derivative. Media previews and
// downloads still use the original, animated asset bytes.
func modelFrame(src image.Image) image.Image {
	const edge = 384
	b := src.Bounds()
	side := max(b.Dx(), b.Dy())
	if side <= edge {
		return src
	}
	dst := image.NewNRGBA(image.Rect(0, 0, max(1, b.Dx()*edge/side), max(1, b.Dy()*edge/side)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func modelImages(frames []image.Image) ([]string, error) {
	return lo.MapErr(frames, func(img image.Image, _ int) (string, error) {
		b, err := pngBytes(modelFrame(img))
		if err != nil {
			return "", err
		}
		return dataURL("image/png", b), nil
	})
}

// Bind a stored image to its exact live revision. Capture only the identifiers,
// so neither the original bytes nor decoded frames survive until revalidation.
func (work *Workspace) querySample(ctx context.Context, q *searchSet, includeFrames bool) (sample, error) {
	input := sample{Text: q.req.Query}
	s := Snapshot{Asset: q.req.ImageData}
	if space, id := q.req.SpaceId, q.req.ImageAssetId; id != "" {
		asset, err := work.asset(ctx, space, id, "")
		if err != nil {
			return sample{}, err
		}
		if asset.Asset == "" {
			return sample{}, domain.ErrSourceNotFound
		}
		s = asset
		version := s.Cursor
		q.validateImage = func(ctx context.Context) error {
			now, err := work.asset(ctx, space, id, "")
			if err == nil && (now.Cursor != version || now.Asset == "") {
				return domain.ErrSourceNotFound
			}
			return err
		}
	}
	if s.Asset == "" {
		return input, nil
	}
	frames, err := s.frames()
	if err != nil {
		return sample{}, err
	}
	q.queryImage = imageVector(frames)
	if includeFrames {
		input.Images, err = modelImages(frames)
	}
	return input, err
}

func (work *Workspace) prepareEmbedding(ctx context.Context, q *searchSet) error {
	req := q.req
	if req.Fact != nil && strings.TrimSpace(req.Query) == "" && req.ImageData == "" && req.ImageAssetId == "" {
		q.mode = "fact"
		return nil
	}
	provider := deploymentEncoder()
	sampleQuery, err := work.querySample(ctx, q, provider != nil)
	if err != nil {
		return err
	}
	if provider == nil {
		// Explicit but incomplete configuration should be visible in the
		// same place as an unavailable encoder, even for lexical hits.
		if os.Getenv("WIKI_EMBED_URL") != "" || os.Getenv("WIKI_EMBED_MODEL") != "" {
			q.mode += "+encoder-offline"
		}
		return nil
	}
	query, stop := context.WithTimeout(ctx, provider.queryTimeout)
	v, err := provider.Embed(query, domain.EmbeddingQuery, []sample{sampleQuery})
	stop()
	if err != nil {
		q.mode += "+encoder-offline"
		return nil
	}
	work.applyQueryVector(ctx, q, provider, v[0])
	return nil
}

func (work *Workspace) applyQueryVector(ctx context.Context, q *searchSet, provider *encoder, vector []float64) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dim, err := work.embeddingDimension(ctx, q.req.SpaceId, provider.model, len(vector))
	if err != nil {
		q.mode += "+encoder-mismatch"
		return
	}
	count, err := work.populate(ctx, q.req.SpaceId, provider, len(vector))
	if err != nil && dim == 0 && count == 0 {
		q.mode += "+encoder-offline"
		return
	}
	// A shared fill may have been started by the background worker without
	// this query's dimension. Check the first committed vectors before scoring.
	if dim == 0 && work.indexer != nil {
		if _, checkErr := work.embeddingDimension(ctx, q.req.SpaceId, provider.model, len(vector)); checkErr != nil {
			q.mode += "+encoder-mismatch"
			return
		}
	}
	q.model, q.semantic, q.threshold = provider.model, vector, provider.threshold
	q.mode += "+multimodal-rrf"
	if err != nil || count == 32 {
		q.mode += "+partial"
	}
}

var errDimension = errors.New("模型与索引维度不一致")

func (work *Workspace) embeddingDimension(ctx context.Context, space, model string, expected int) (int, error) {
	dim, err := ops.SpaceID(space).EmbeddingDimension(ctx, work.store.Q(ctx), model)
	if err == nil && expected != 0 && dim != 0 && dim != int64(expected) {
		return 0, errDimension
	}
	return int(dim), err
}

func (work *Workspace) pendingSamples(ctx context.Context, space, model string, limit int) ([]pendingSample, error) {
	rows := readRows(ops.SpaceID(space).Model(model).PendingEmbeddings(ctx, work.store.Q(ctx), int64(limit)))
	return collect(rows, func(row queries.PendingEmbeddingsRow) (pendingSample, error) {
		item := pendingSample{id: row.ID}
		err := json.Unmarshal([]byte(row.Payload), &item.fragment)
		if err == nil && item.Entry == nil {
			err = errors.New("缺少检索条目")
		}
		return item, err
	})
}

var errEmbeddingStale = errors.New("source content changed during embedding")

type embeddingBatch struct {
	Space, Snapshot, Model string
}

// Re-read a bounded batch with its current epoch. No transaction spans an
// encoder call. Reject the entire result if the underlying content changed.
func (work *Workspace) fillEmbeddings(ctx context.Context, space string, e *encoder, limit, dim int) (int, error) {
	count := 0
	for count < limit {
		var token string
		var batch []pendingSample
		err := work.store.InTx(ctx, func(ctx context.Context) error {
			var err error
			token, err = work.store.Q(ctx).IndexEpoch(ctx, space)
			if err != nil {
				return err
			}
			batch, err = work.pendingSamples(ctx, space, e.model, min(domain.EmbeddingBatchSize, limit-count))
			return err
		})
		if err != nil || len(batch) == 0 {
			return count, err
		}
		vectors, err := work.embedBatch(ctx, space, e, batch, token)
		if err != nil {
			return count, err
		}
		if err = work.storeVectors(ctx, embeddingBatch{Space: space, Snapshot: token, Model: e.model}, batch, vectors, dim); err != nil {
			return count, err
		}
		count += len(batch)
	}
	return count, nil
}

func (work *Workspace) unchanged(ctx context.Context, space, expected string) error {
	token, err := work.store.Q(ctx).IndexEpoch(ctx, space)
	if err != nil {
		return err
	}
	if token != expected {
		return errEmbeddingStale
	}
	return nil
}

func (work *Workspace) embedBatch(ctx context.Context, space string, e *encoder, batch []pendingSample, token string) ([][]float64, error) {
	window := embeddingWindow{vectors: make([][]float64, len(batch))}
	if err := window.encode(ctx, work, space, token, e, batch); err != nil {
		return nil, err
	}
	for _, v := range window.vectors {
		if len(v) != len(window.vectors[0]) || !domain.NormalizeEmbedding(v) {
			return nil, errors.New("条目合并后的向量无效")
		}
	}
	return window.vectors, nil
}

func (work *Workspace) evidenceFrames(ctx context.Context, space, ref, text string) (sample, error) {
	id, version, _ := splitRef(ref)
	asset, err := work.asset(ctx, space, id, version)
	if err != nil {
		return sample{}, err
	}
	if caption := asset.explicitCaption(); caption != "" {
		text = caption + "\n" + text
	}
	frames, err := asset.frames()
	if err != nil {
		return sample{}, err
	}
	images, err := modelImages(frames)
	return sample{Text: text, Images: images}, err
}

func (work *Workspace) storeVectors(ctx context.Context, cut embeddingBatch, batch []pendingSample, vectors [][]float64, dim int) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.unchanged(ctx, cut.Space, cut.Snapshot); err != nil {
			return err
		}
		current, err := work.embeddingDimension(ctx, cut.Space, cut.Model, dim)
		if err != nil {
			return err
		}
		dim = cmp.Or(dim, current)
		for i, v := range vectors {
			if dim != 0 && len(v) != dim {
				return errDimension
			}
			if err := ops.SpaceID(cut.Space).Model(cut.Model).
				Embedding(encodeVector(v)).ID(batch[i].id).
				NewEmbedding(ctx, work.store.Q(ctx)); err != nil {
				return err
			}
			if err := work.storeMounts(ctx, cut, batch[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

func (work *Workspace) storeMounts(ctx context.Context, cut embeddingBatch, row pendingSample) error {
	if len(row.Entry.MediaRefs) < 2 {
		return nil
	}
	for _, ref := range row.Entry.MediaRefs {
		v := row.mounts[ref]
		if len(v) == 0 {
			return errors.New("缺少媒体引用向量")
		}
		if err := ops.SpaceID(cut.Space).Model(cut.Model).
			AssetRef(ref).AssetRefFilter(ref).Embedding(encodeVector(v)).ID(row.id).
			NewMediaEmbedding(ctx, work.store.Q(ctx)); err != nil {
			return err
		}
	}
	return nil
}
