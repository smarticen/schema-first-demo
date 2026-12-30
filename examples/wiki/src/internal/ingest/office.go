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

func (z officeArchive) read(name string) ([]byte, error) {
	f := z[name]
	if f == nil {
		return nil, errors.New("文档内部引用缺失")
	}
	r, err := f.Open()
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

type paragraph struct {
	text   string
	images []string
}

type wordSection struct {
	file, label string
}

type officeText struct {
	chunks   []paragraph
	refs     officeReferences
	sections []wordSection
}

type richText struct {
	officeText
	text     strings.Builder
	images   []string
	url, end string
	length   int
}

func (r *richText) overflow() bool {
	return r.length+r.text.Len() > MaxFile || len(r.chunks) > maxParts || len(r.sections) > maxParts
}

func (z officeArchive) paragraphs(name string) (officeText, error) {
	var r richText
	raw, err := z.read(name)
	if err != nil {
		return r.officeText, err
	}
	r.refs, err = z.links(name)
	if err != nil {
		return r.officeText, err
	}
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	for {
		if r.overflow() {
			return r.officeText, errLimit
		}
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			if len(r.images) > 0 || r.text.Len() > 0 {
				r.finish("p")
			}
			return r.officeText, nil
		}
		if err != nil {
			return r.officeText, err
		}
		switch tag := token.(type) {
		case xml.StartElement:
			if err = r.start(decoder, tag); err != nil {
				return r.officeText, err
			}
		case xml.EndElement:
			r.finish(tag.Name.Local)
		}
	}
}

func relationID(tag xml.StartElement) string {
	for _, a := range tag.Attr {
		if a.Name.Local == "id" {
			return a.Value
		}
	}
	return ""
}

func (r *richText) start(decoder *xml.Decoder, tag xml.StartElement) error {
	switch tag.Name.Local {
	case "fld":
		for _, attr := range tag.Attr {
			if attr.Name.Local == "type" && strings.EqualFold(attr.Value, "slidenum") {
				return decoder.Skip()
			}
		}
	case "hyperlink":
		r.url, r.end = r.refs.urls[relationID(tag)], "hyperlink"
	case "hlinkClick":
		// In DrawingML the hyperlink property comes before a run's text.
		r.url, r.end = r.refs.urls[relationID(tag)], "r"
	case "headerReference", "footerReference":
		target := r.refs.files[relationID(tag)]
		part := strings.TrimSuffix(tag.Name.Local, "Reference")
		if strings.HasPrefix(target, "word/"+part) && strings.HasSuffix(target, ".xml") {
			label := "页眉"
			if part == "footer" {
				label = "页脚"
			}
			r.sections = append(r.sections, wordSection{target, label})
		}
	}
	return readRun(decoder, tag, &r.text, &r.images)
}

func (r *richText) finish(tag string) {
	if r.end == tag {
		if r.url != "" {
			r.text.WriteString(" (" + r.url + ")")
		}
		r.url, r.end = "", ""
	}
	if tag == "p" {
		r.length += r.text.Len()
		r.chunks = append(r.chunks, paragraph{strings.TrimSpace(r.text.String()), r.images})
		r.text.Reset()
		r.images = nil
		r.url, r.end = "", ""
	}
}

func readRun(decoder *xml.Decoder, tag xml.StartElement, text *strings.Builder, images *[]string) error {
	switch tag.Name.Local {
	case "t":
		var value string
		if err := decoder.DecodeElement(&value, &tag); err != nil {
			return err
		}
		text.WriteString(value)
	case "tab", "br":
		text.WriteString(" ")
	case "blip", "imagedata":
		for _, a := range tag.Attr {
			if tag.Name.Local == "blip" && a.Name.Local == "embed" ||
				tag.Name.Local == "imagedata" && a.Name.Local == "id" {
				*images = append(*images, a.Value)
			}
		}
	}
	return nil
}

func (z officeArchive) embed(d *Document, at int, ids []string, links map[string]string) error {
	for _, rid := range ids {
		key := links[rid]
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
		return z.word(d)
	}
	if z["ppt/presentation.xml"] == nil {
		return errors.New("缺少正文或幻灯片目录")
	}
	d.MIME = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	links, err := z.links("ppt/presentation.xml")
	if err != nil {
		return err
	}
	order, err := z.slideOrder()
	if err != nil {
		return err
	}
	for i, id := range order {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = z.slide(d, i+1, links.files[id]); err != nil {
			return err
		}
	}
	return nil
}
func (z officeArchive) word(d *Document) error {
	d.MIME = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	main, err := z.paragraphs("word/document.xml")
	if err != nil {
		return err
	}
	if err = z.wordPart(d, main, wordSection{}); err != nil {
		return err
	}
	// Reference order is stable. Do not enumerate orphaned header/footer
	// files left behind by an editor, and don't renumber body paragraphs.
	seen := map[string]bool{}
	for _, section := range main.sections {
		if seen[section.file] {
			continue
		}
		seen[section.file] = true
		part, err := z.paragraphs(section.file)
		if err != nil {
			return err
		}
		if err = z.wordPart(d, part, section); err != nil {
			return err
		}
	}
	return nil
}

func (z officeArchive) wordPart(d *Document, part officeText, section wordSection) error {
	for i, p := range part.chunks {
		if p.text == "" && len(p.images) > 0 {
			p.text = "插图"
		}
		if p.text == "" {
			continue
		}
		loc := fmt.Sprintf("paragraph=%d", i+1)
		if section.file != "" {
			name := strings.TrimSuffix(path.Base(section.file), ".xml")
			loc = "section=" + url.QueryEscape(name) + "&" + loc
			p.text = section.label + " · " + p.text
		}
		at := d.add(p.text, loc)
		if err := z.embed(d, at, p.images, part.refs.files); err != nil {
			return err
		}
	}
	return nil
}

func (z officeArchive) slideOrder() ([]string, error) {
	raw, err := z.read("ppt/presentation.xml")
	if err != nil {
		return nil, err
	}
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	var out []string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		tag, ok := token.(xml.StartElement)
		if !ok || tag.Name.Local != "sldId" {
			continue
		}
		for _, a := range tag.Attr {
			if a.Name.Local == "id" && a.Name.Space != "" {
				out = append(out, a.Value)
			}
		}
	}
}
func (z officeArchive) slide(d *Document, n int, file string) error {
	chunks, err := z.paragraphs(file)
	if err != nil {
		return err
	}
	links := chunks.refs.files
	var text, images []string
	for _, p := range chunks.chunks {
		text = append(text, p.text)
		images = append(images, p.images...)
	}
	notes, pictures, err := z.speakerNotes(links)
	if err != nil {
		return err
	}
	content := strings.TrimSpace(strings.Join(append(text, notes...), "\n"))
	if content == "" && (len(images) > 0 || len(pictures) > 0) {
		content = "幻灯片插图"
	}
	at := d.add(content, fmt.Sprintf("slide=%d", n))
	if err = z.embed(d, at, images, links); err != nil {
		return err
	}
	for _, p := range pictures {
		if err = z.embed(d, at, p.ids, p.links); err != nil {
			return err
		}
	}
	return nil
}

// Relationships in the notes part have their own namespace. In
// particular, rId1 in a note need not be rId1 on the slide.
type noteImages struct {
	ids   []string
	links map[string]string
}

func (z officeArchive) speakerNotes(links map[string]string) ([]string, []noteImages, error) {
	var text []string
	var pictures []noteImages
	for _, key := range slices.Compact(slices.Sorted(maps.Values(links))) {
		if !strings.HasPrefix(key, "ppt/notesSlides/") {
			continue
		}
		notes, err := z.paragraphs(key)
		if err != nil {
			return nil, nil, err
		}
		var ids []string
		for _, p := range notes.chunks {
			if p.text != "" {
				text = append(text, "演讲者备注 · "+p.text)
			}
			ids = append(ids, p.images...)
		}
		if len(ids) > 0 {
			pictures = append(pictures, noteImages{ids, notes.refs.files})
		}
	}
	return text, pictures, nil
}
