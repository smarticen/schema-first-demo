// Package ingest is the connector-independent document parser. Locators
// describe one original occurrence, never a global identity for its bytes.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	Revision    = "wiki-parser/4"
	MaxFile     = 12 << 20
	maxExpanded = 64 << 20
	maxParts    = 10000
)

type Part struct{ Text, Locator string }
type Picture struct {
	At        int
	Line      int
	Caption   string
	URL, MIME string
	Bytes     []byte
}
type Document struct {
	MIME   string
	Parts  []Part
	Images []Picture
	size   int
}

var gap = regexp.MustCompile("\n[ \t]*\n(?:[ \t]*\n)*")
var errLimit = errors.New("正文、插图或解压内容超出处理上限")

func (d *Document) add(text, locator string) int {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	if d.size > MaxFile || len(d.Parts) > maxParts {
		d.size = MaxFile + 1
		return 0
	}
	text = gap.ReplaceAllString(text, "\n")
	d.Parts = append(d.Parts, Part{text, locator})
	d.size += len(text)
	return len(d.Parts)
}
func (d *Document) picture(at int, raw []byte) {
	typ := http.DetectContentType(raw)
	if !strings.HasPrefix(typ, "image/") {
		return
	}
	d.Images = append(d.Images, Picture{At: at, MIME: typ, Bytes: raw})
}
func (d *Document) validate() error {
	if len(d.Parts) == 0 {
		return errors.New("无法提取正文，请检查文件是否损坏或需要文字识别")
	}
	if d.size > MaxFile || len(d.Parts) > maxParts || len(d.Images) > 128 {
		return errLimit
	}
	total := 0
	for _, p := range d.Images {
		total += len(p.Bytes)
		if total > maxExpanded || p.At < 1 || p.At > len(d.Parts) {
			return errLimit
		}
	}
	return nil
}

type Parser func(context.Context, string, []byte, *Document) error

var supported = map[string]Parser{
	".txt": plain, ".md": plain, ".markdown": plain,
	".html": htmlPage, ".htm": htmlPage,
	".csv": csvRows, ".tsv": csvRows, ".xlsx": spreadsheet,
	".pdf": pdfDocument, ".pptx": office, ".docx": office,
	".ppt": legacyOffice, ".doc": legacyOffice,
	".png": imageFile, ".jpg": imageFile, ".jpeg": imageFile, ".gif": imageFile, ".webp": imageFile,
}

func Supported(name string) bool { return supported[strings.ToLower(filepath.Ext(name))] != nil }

// SelfContained is an allowlist. For formats with external pictures the
// host file alone cannot prove the identity of the rendered projection.
func SelfContained(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".pdf", ".csv", ".tsv", ".xlsx", ".doc", ".docx", ".ppt", ".pptx", ".png", ".jpeg", ".jpg", ".gif", ".webp":
		return true
	}
	return false
}

func Parse(ctx context.Context, name string, raw []byte) (*Document, error) {
	return ParseAt(ctx, name, raw, "")
}

// ParseAt accepts the original page address for resolving HTML references.
// Only the connector fetches resources, under its existing access rules.
func ParseAt(ctx context.Context, name string, raw []byte, origin string) (*Document, error) {
	if len(raw) == 0 || len(raw) > MaxFile {
		return nil, errLimit
	}
	ext := strings.ToLower(filepath.Ext(name))
	parser := supported[ext]
	if parser == nil {
		return nil, errors.New("尚不支持该文件格式")
	}
	d := &Document{}
	if ext == ".html" || ext == ".htm" {
		name = origin
	}
	if err := parser(ctx, name, raw, d); err != nil {
		return nil, err
	}
	if err := d.validate(); err != nil {
		return nil, err
	}
	return d, ctx.Err()
}

func imageFile(_ context.Context, name string, raw []byte, d *Document) error {
	d.MIME = http.DetectContentType(raw)
	if !strings.HasPrefix(d.MIME, "image/") {
		return errors.New("图片类型不匹配")
	}
	d.picture(d.add(name, "image=1"), raw)
	return nil
}

var inlineImage = regexp.MustCompile(`!\[([^\]\n]*)\]\(([^()\s]+)\)`)

func plain(_ context.Context, name string, raw []byte, d *Document) error {
	if !utf8.Valid(raw) {
		return errors.New("文本须使用 UTF-8 编码")
	}
	d.MIME = "text/markdown"
	if strings.EqualFold(filepath.Ext(name), ".txt") {
		d.MIME = "text/plain"
	}
	text := strings.TrimPrefix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\ufeff")
	for index, chunk := range gap.Split(text, -1) {
		if d.MIME == "text/markdown" {
			chunk = d.markdownMedia(chunk)
		}
		d.add(chunk, fmt.Sprintf("block=%d", index+1))
	}
	return nil
}
func (d *Document) markdownMedia(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		lines[i] = inlineImage.ReplaceAllStringFunc(line, func(markup string) string {
			parts := inlineImage.FindStringSubmatch(markup)
			d.Images = append(d.Images, Picture{At: len(d.Parts) + 1, Line: i + 1, Caption: strings.TrimSpace(parts[1]), URL: parts[2]})
			if parts[1] != "" {
				return parts[1]
			}
			return "插图"
		})
	}
	return strings.Join(lines, "\n")
}

// Structured preserves native block identities of cloud documents.
func Structured(raw []byte, parts []Part, pictures []Picture) (*Document, error) {
	if len(raw) == 0 || len(raw) > MaxFile {
		return nil, errLimit
	}
	d := &Document{MIME: "application/json", Images: pictures}
	for _, part := range parts {
		if d.add(part.Text, part.Locator) == 0 {
			return nil, errLimit
		}
	}
	return d, d.validate()
}
