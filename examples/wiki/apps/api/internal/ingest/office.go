package ingest

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/samber/lo"
)

type officeArchive map[string]*zip.File

func openOffice(raw []byte) (officeArchive, error) {
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, errors.New("无法识别 Office 文件或文件已加密")
	}
	files := officeArchive{}
	remain := uint64(maxExpanded)
	for _, f := range z.File {
		if len(files) > 5000 || f.UncompressedSize64 > remain {
			return nil, errLimit
		}
		remain -= f.UncompressedSize64
		if f.Flags&1 != 0 {
			return nil, errors.New("请先解除文档加密")
		}
		files[f.Name] = f
	}
	return files, nil
}

func (z officeArchive) open(name string) (io.ReadCloser, error) {
	f := z[name]
	if f == nil {
		return nil, errors.New("文档内部引用缺失")
	}
	return f.Open()
}

func (z officeArchive) read(name string) ([]byte, error) {
	r, err := z.open(name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, maxExpanded))
}

type relation struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
	Mode   string `xml:"TargetMode,attr"`
}

type officeReferences struct {
	files map[string]string
	urls  map[string]string
}

func (z officeArchive) links(name string) (officeReferences, error) {
	index := officeReferences{files: map[string]string{}, urls: map[string]string{}}
	file := path.Join(path.Dir(name), "_rels", path.Base(name)+".rels")
	if z[file] == nil {
		return index, nil
	}
	raw, err := z.read(file)
	if err != nil {
		return index, err
	}
	var rels struct {
		Items []relation `xml:"Relationship"`
	}
	if err = xml.Unmarshal(raw, &rels); err != nil {
		return index, err
	}
	for _, rel := range rels.Items {
		if strings.EqualFold(rel.Mode, "External") {
			if strings.HasSuffix(rel.Type, "/hyperlink") {
				index.urls[rel.ID] = permittedLink(rel.Target)
			}
			continue
		}
		target := path.Join(path.Dir(name), rel.Target)
		if strings.HasPrefix(rel.Target, "/") {
			target = strings.TrimPrefix(rel.Target, "/")
		}
		index.files[rel.ID] = target
	}
	return index, nil
}

// Decode directly from the bounded ZIP member. Relationship IDs and slide
// numbers are namespace-sensitive, so match the XML tokens before projection.
func (z officeArchive) scan(ctx context.Context, name string, visit func(*xml.Decoder, xml.Token) error) error {
	r, err := z.open(name)
	if err != nil {
		return err
	}
	defer r.Close()
	decoder := xml.NewDecoder(io.LimitReader(r, maxExpanded+1))
	for ctx.Err() == nil {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err = visit(decoder, token); err != nil {
			return err
		}
	}
	return ctx.Err()
}

type richText struct {
	officeReferences
	text             strings.Builder
	images, sections []string
	url, end         string
	count, length    int
	emit             func(int, string, []string) error
}

func (r *richText) flush() error {
	r.length += r.text.Len()
	r.count++
	if r.length > MaxFile || r.count > maxParts {
		return errLimit
	}
	err := r.emit(r.count, strings.TrimSpace(r.text.String()), r.images)
	r.text.Reset()
	r.images = nil
	r.url, r.end = "", ""
	return err
}

func (r *richText) token(decoder *xml.Decoder, token xml.Token) error {
	if r.length+r.text.Len() > MaxFile || len(r.sections) > maxParts {
		return errLimit
	}
	switch tag := token.(type) {
	case xml.StartElement:
		return r.start(decoder, tag)
	case xml.EndElement:
		if r.end == tag.Name.Local {
			if r.url != "" {
				r.text.WriteString(" (" + r.url + ")")
			}
			r.url, r.end = "", ""
		}
		if tag.Name.Local == "p" {
			return r.flush()
		}
	}
	return nil
}

func (r *richText) start(decoder *xml.Decoder, tag xml.StartElement) error {
	name := tag.Name.Local
	switch name {
	case "t":
		var value string
		if err := decoder.DecodeElement(&value, &tag); err != nil {
			return err
		}
		r.text.WriteString(value)
	case "tab", "br":
		r.text.WriteByte(' ')
	case "hyperlink", "hlinkClick", "headerReference", "footerReference":

		r.reference(tag)
	case "fld":
		if slices.ContainsFunc(tag.Attr, func(a xml.Attr) bool { return a.Name.Local == "type" && strings.EqualFold(a.Value, "slidenum") }) {
			return decoder.Skip()
		}
	case "blip", "imagedata":
		ref := lo.Ternary(name == "blip", "embed", "id")
		for _, a := range tag.Attr {
			if a.Name.Local == ref {
				r.images = append(r.images, r.files[a.Value])
			}
		}
	}
	return nil
}

func (r *richText) reference(tag xml.StartElement) {
	a, _ := lo.Find(tag.Attr, func(a xml.Attr) bool { return a.Name.Local == "id" })
	switch name := tag.Name.Local; name {
	case "hyperlink":
		r.url, r.end = r.urls[a.Value], "hyperlink"
	case "hlinkClick":
		// In DrawingML the hyperlink property comes before a run's text.
		r.url, r.end = r.urls[a.Value], "r"
	default:
		target := r.files[a.Value]
		if strings.HasPrefix(target, "word/"+strings.TrimSuffix(name, "Reference")) && strings.HasSuffix(target, ".xml") {
			r.sections = append(r.sections, target)
		}
	}
}

// Each XML part owns its relationship table, including speaker notes.
func (z officeArchive) paragraphs(ctx context.Context, name string, emit func(int, string, []string) error) (*richText, error) {
	refs, err := z.links(name)
	if err != nil {
		return nil, err
	}
	r := &richText{officeReferences: refs, emit: emit}
	err = z.scan(ctx, name, r.token)
	if err == nil && (len(r.images) > 0 || r.text.Len() > 0) {
		err = r.flush()
	}
	return r, err
}

func (z officeArchive) embed(d *Document, at int, images []string) error {
	for _, key := range images {
		if key == "" {
			continue
		}
		raw, err := z.read(key)
		if err != nil {
			return err
		}
		d.picture(at, raw)
		if len(d.Images) > 128 {
			return errLimit
		}
	}
	return nil
}

func office(ctx context.Context, _ string, raw []byte, d *Document) error {
	z, err := openOffice(raw)
	if err != nil {
		return err
	}
	if z["word/document.xml"] != nil {
		return z.word(ctx, d)
	}
	if z["ppt/presentation.xml"] == nil {
		return errors.New("缺少正文或幻灯片目录")
	}
	d.MIME = slidesType
	links, err := z.links("ppt/presentation.xml")
	if err != nil {
		return err
	}
	order, err := z.slideOrder(ctx)
	if err != nil {
		return err
	}
	for i, id := range order {
		if err = z.slide(ctx, d, i+1, links.files[id]); err != nil {
			return err
		}
	}
	return nil
}
func (z officeArchive) word(ctx context.Context, d *Document) error {
	d.MIME = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	// Keep reference order and paragraph numbering, excluding orphaned sections.
	files := []string{"word/document.xml"}
	seen := map[string]bool{}
	for i := 0; i < len(files); i++ {
		file := files[i]
		if seen[file] {
			continue
		}
		seen[file] = true
		prefix, locator := "", ""
		if i > 0 {
			name := strings.TrimSuffix(path.Base(file), ".xml")
			locator = "section=" + url.QueryEscape(name) + "&"
			prefix = "页眉 · "
			if strings.HasPrefix(file, "word/footer") {
				prefix = "页脚 · "
			}
		}
		part, err := z.paragraphs(ctx, file, func(n int, text string, images []string) error {
			if text == "" && len(images) > 0 {
				text = "插图"
			}
			if text == "" {
				return nil
			}
			at := d.add(prefix+text, locator+fmt.Sprintf("paragraph=%d", n))
			return z.embed(d, at, images)
		})
		if err != nil {
			return err
		}
		if i == 0 {
			files = append(files, part.sections...)
		}
	}
	return nil
}

func (z officeArchive) slideOrder(ctx context.Context) ([]string, error) {
	var out []string
	err := z.scan(ctx, "ppt/presentation.xml", func(_ *xml.Decoder, token xml.Token) error {
		if tag, ok := token.(xml.StartElement); ok && tag.Name.Local == "sldId" {
			for _, a := range tag.Attr {
				if a.Name.Local == "id" && a.Name.Space != "" {
					out = append(out, a.Value)
				}
			}
		}
		return nil
	})
	return out, err
}

func (z officeArchive) slide(ctx context.Context, d *Document, n int, file string) error {
	var text, images []string
	prefix := ""
	collect := func(_ int, body string, media []string) error {
		if prefix == "" || body != "" {
			text = append(text, prefix+body)
		}
		images = append(images, media...)
		return nil
	}
	slide, err := z.paragraphs(ctx, file, collect)
	if err != nil {
		return err
	}
	prefix = "演讲者备注 · "
	for _, key := range slices.Compact(slices.Sorted(maps.Values(slide.files))) {
		if strings.HasPrefix(key, "ppt/notesSlides/") {
			if _, err = z.paragraphs(ctx, key, collect); err != nil {
				return err
			}
		}
	}
	content := strings.TrimSpace(strings.Join(text, "\n"))
	if content == "" && len(images) > 0 {
		content = "幻灯片插图"
	}
	return z.embed(d, d.add(content, fmt.Sprintf("slide=%d", n)), images)
}
