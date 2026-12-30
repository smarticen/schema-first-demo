package biz

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	queries "example.com/wiki/internal/queries"
	"golang.org/x/image/draw"
)

// Off by default. Only the deployment can choose a trusted model endpoint.
// The query is encoded independently and never inserted into the index.
type encoder struct {
	endpoint, model            string
	threshold                  float64
	queryTimeout, batchTimeout time.Duration
}
type sample struct {
	Text   string   `json:"text"`
	Images []string `json:"images,omitempty"`
	// Only used to place the response. Source identifiers never leave the app.
	mount string
}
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
	return &encoder{
		endpoint: endpoint, model: model, threshold: threshold,
		queryTimeout: retrievalTimeout("WIKI_EMBED_QUERY_TIMEOUT", 10*time.Second),
		batchTimeout: retrievalTimeout("WIKI_EMBED_BATCH_TIMEOUT", time.Minute),
	}
}
func (e *encoder) encode(ctx context.Context, inputs []sample) ([][]float64, error) {
	data, err := json.Marshal(map[string]any{"model": e.model, "inputs": inputs})
	if err != nil {
		return nil, err
	}
	if len(data) > 64<<20 {
		return nil, errors.New("向量请求过大")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: max(e.queryTimeout, e.batchTimeout), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeEmbeddings(resp, len(inputs))
}

func decodeEmbeddings(resp *http.Response, expected int) ([][]float64, error) {
	var out struct {
		Vectors [][]float64 `json:"vectors"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out) != nil || len(out.Vectors) != expected {
		return nil, errors.New("向量模型响应无效")
	}
	for _, vec := range out.Vectors {
		if len(vec) == 0 || len(vec) > 4096 || len(vec) != len(out.Vectors[0]) || !normalizeEmbedding(vec) {
			return nil, errors.New("向量维度或数值错误")
		}
	}
	return out.Vectors, nil
}

// Normalize before pooling so a provider's arbitrary output scale cannot
// change frame weighting. Reject subnormal, zero and nonfinite vectors.
func normalizeEmbedding(v []float64) bool {
	var norm float64
	for _, x := range v {
		if math.Abs(x) > 1e10 {
			return false
		}
		norm += x * x
	}
	if !(norm > 1e-40) {
		return false
	}
	norm = math.Sqrt(norm)
	for i := range v {
		v[i] /= norm
	}
	return true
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

func (s Snapshot) images() ([]string, error) {
	frames, err := s.frames()
	if err != nil {
		return nil, err
	}
	var data []string
	for _, img := range frames {
		b, err := pngBytes(modelFrame(img))
		if err != nil {
			return nil, err
		}
		data = append(data, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(b))
	}
	return data, nil
}

// Bind an existing media query to the exact live revision. An uploaded
// query has no source record and never becomes an asset or a search row.
type assetInput struct {
	work               *Workspace
	space, id, version string
}

func (a *assetInput) validate(ctx context.Context) error {
	if a == nil {
		return nil
	}
	now, err := a.work.asset(ctx, a.space, a.id, "")
	if err != nil {
		return err
	}
	if now.Cursor != a.version || now.Asset == "" {
		return gen.ErrSourceNotFound
	}
	return nil
}

func (work *Workspace) querySample(ctx context.Context, q *searchSet, includeFrames bool) (sample, error) {
	var err error
	s := Snapshot{Asset: q.req.ImageData}
	sampleQuery := sample{Text: q.req.Query}
	if q.req.ImageAssetId != "" {
		s, err = work.asset(ctx, q.req.SpaceId, q.req.ImageAssetId, "")
		if err != nil {
			return sample{}, err
		}
		if s.Asset == "" {
			return sample{}, gen.ErrSourceNotFound
		}
		q.input = &assetInput{work, q.req.SpaceId, q.req.ImageAssetId, s.Cursor}
	}
	if s.Asset != "" {
		q.queryImage, err = s.Vector()
		if err != nil {
			return sample{}, err
		}
		if includeFrames {
			sampleQuery.Images, err = s.images()
		}
	}
	return sampleQuery, err
}

func (work *Workspace) prepareEmbedding(ctx context.Context, q *searchSet) error {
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
	v, err := provider.encode(query, []sample{sampleQuery})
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
	dim, err := work.embeddingDimension(ctx, q.req.SpaceId, provider.model)
	if err != nil || (dim != 0 && dim != len(vector)) {
		q.mode += "+encoder-mismatch"
		return
	}
	q.model, q.semantic, q.threshold = provider.model, vector, provider.threshold
	count, err := work.populate(ctx, q.req.SpaceId, provider, len(q.semantic))
	if err != nil && dim == 0 && count == 0 {
		q.mode += "+encoder-offline"
		q.semantic = nil
		return
	}
	q.mode += "+multimodal-rrf"
	if err != nil || count == 32 {
		q.mode += "+partial"
	}
}

func (work *Workspace) embeddingDimension(ctx context.Context, space, model string) (int, error) {
	dim, err := ops.SpaceID(space).EmbeddingDimension(ctx, work.store.Q(ctx), model)
	return int(dim), err
}

func (work *Workspace) pendingSamples(ctx context.Context, space, model string, limit int) ([]pendingSample, error) {
	var pending []pendingSample
	err := readRows(ops.SpaceID(space).Model(model).PendingEmbeddings(ctx, work.store.Q(ctx), int64(limit))).each(func(record queries.PendingEmbeddingsRow) error {
		var item pendingSample
		var payload string
		item.id, payload = record.ID, record.Payload
		if err := json.Unmarshal([]byte(payload), &item.fragment); err != nil {
			return err
		}
		if item.Entry == nil {
			return errors.New("缺少检索条目")
		}
		pending = append(pending, item)
		return nil
	})
	return pending, err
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
			batch, err = work.pendingSamples(ctx, space, e.model, min(8, limit-count))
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
	window := embeddingWindow{batch: batch, vectors: make([][]float64, len(batch)), provider: e, space: space, token: token}
	for i := range batch {
		if err := window.collect(ctx, work, i); err != nil {
			return nil, err
		}
	}
	if err := window.flush(ctx, work); err != nil {
		return nil, err
	}
	for _, v := range window.vectors {
		if len(v) != len(window.vectors[0]) || !normalizeEmbedding(v) {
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
	frames, err := asset.images()
	return sample{Text: text, Images: frames}, err
}

func (work *Workspace) storeVectors(ctx context.Context, cut embeddingBatch, batch []pendingSample, vectors [][]float64, dim int) error {
	return work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.unchanged(ctx, cut.Space, cut.Snapshot); err != nil {
			return err
		}
		current, err := work.embeddingDimension(ctx, cut.Space, cut.Model)
		if err != nil {
			return err
		}
		for i, v := range vectors {
			if dim != 0 && len(v) != dim || current != 0 && len(v) != current {
				return errors.New("模型与索引维度不一致")
			}
			if err := work.store.Q(ctx).NewEmbedding(ctx, queries.NewEmbeddingParams{
				Model:     cut.Model,
				Embedding: encodeVector(v),
				ID:        batch[i].id,
				SpaceID:   cut.Space,
			}); err != nil {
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
		if err := work.store.Q(ctx).NewMediaEmbedding(ctx, queries.NewMediaEmbeddingParams{
			Model:          cut.Model,
			AssetRef:       ref,
			Embedding:      encodeVector(v),
			ID:             row.id,
			SpaceID:        cut.Space,
			AssetRefFilter: ref,
		}); err != nil {
			return err
		}
	}
	return nil
}
