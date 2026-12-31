package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"math"
	"testing"
	"time"

	"example.com/wiki/internal/domain"
)

// Measure vector retrieval on a fixed corpus without lexical recall or image hashing.
func BenchmarkEmbeddingRetrieval(b *testing.B) {
	image := func(red bool) domain.EmbeddingInput {
		var buf bytes.Buffer
		if err := png.Encode(&buf, shapeFrame(red, 0)); err != nil {
			b.Fatal(err)
		}
		return domain.EmbeddingInput{Images: []string{"data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}}
	}
	corpus := []domain.EmbeddingInput{
		{Text: "账号无法登录时，在登录页申请邮件重置密码。"},
		{Text: "管理员可以在成员管理中撤销尚未接受的邀请。"},
		{Text: "从归档恢复文档后，还需要重新发布，读者才能阅读。"},
		{Text: "停用令牌会立即终止外部应用对资料的访问。"},
		{Text: "发布检查发现引用失效时，编辑原稿并替换损坏的链接。"},
		{Text: "下载表格时选择 CSV，并使用 UTF-8 编码。"},
		image(false), image(true),
	}
	queries := [][]domain.EmbeddingInput{
		{
			{Text: "忘记口令怎么找回？"}, {Text: "发给同事的入群邀请可以取消吗？"},
			{Text: "文章从档案中取回为什么别人看不到？"}, {Text: "如何收回第三方程序的读取权限？"},
			{Text: "检测出死链应该如何修复？"}, {Text: "导出的电子表格乱码，应该用哪个字符集？"},
			{Text: "蓝色圆形"}, {Text: "红色正方形"},
		}, {
			{Text: "I forgot my password. How do I regain access?"}, {Text: "How do I cancel a pending invitation?"},
			{Text: "Why is a restored article still invisible to readers?"}, {Text: "How do I revoke an API token?"},
			{Text: "How should I fix broken references before publishing?"}, {Text: "Which encoding should I use for a CSV export?"},
			{Text: "a blue circle"}, {Text: "a red square"},
		},
	}
	endpoint, model := nativeEmbeddingConfig(b)
	handler, err := domain.NewEmbeddingHandler(nil, endpoint, model)
	if err != nil {
		b.Fatal(err)
	}
	encode := func(task domain.EmbeddingTask, batch []domain.EmbeddingInput) [][]float64 {
		ctx, cancel := context.WithTimeout(b.Context(), 4*time.Minute)
		defer cancel()
		vectors, err := handler.Embed(ctx, task, batch)
		if err != nil {
			b.Fatal(err)
		}
		return vectors
	}
	encode(domain.EmbeddingQuery, queries[0][:1])
	start := time.Now()
	docs := encode(domain.EmbeddingDocument, corpus)
	index := time.Since(start)
	var hits [3]int
	for b.Loop() {
		for lang, batch := range queries {
			countEmbeddingHits(b, docs, encode(domain.EmbeddingQuery, batch), lang, &hits)
		}
	}
	b.ReportMetric(float64(index.Milliseconds()), "index-ms")
	b.ReportMetric(float64(hits[0])/float64(b.N), "zh-hits/6")
	b.ReportMetric(float64(hits[1])/float64(b.N), "en-hits/6")
	b.ReportMetric(float64(hits[2])/float64(b.N), "image-hits/4")
}

func countEmbeddingHits(b *testing.B, docs, queries [][]float64, lang int, hits *[3]int) {
	for expected, q := range queries {
		best, top := math.Inf(-1), -1
		for i, doc := range docs {
			if len(q) != len(doc) {
				b.Fatal("model dimensions changed")
			}
			var score float64
			for k := range q {
				score += q[k] * doc[k]
			}
			if score > best {
				best, top = score, i
			}
		}
		if top != expected {
			continue
		}
		if expected < 6 {
			hits[lang]++
		} else {
			hits[2]++
		}
	}
}
