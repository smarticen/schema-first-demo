package ingest

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func pictureBytes(t *testing.T, c color.Color) []byte {
	t.Helper()
	var raw bytes.Buffer
	g := image.NewPaletted(image.Rect(0, 0, 16, 16), color.Palette{c})
	require(t, gif.Encode(&raw, g, nil))
	return raw.Bytes()
}

func openXML(t *testing.T, filename string, files map[string]string) *Document {
	t.Helper()
	var raw bytes.Buffer
	z := zip.NewWriter(&raw)
	for name, text := range files {
		part, err := z.Create(name)
		require(t, err)
		_, err = part.Write([]byte(text))
		require(t, err)
	}
	require(t, z.Close())
	d, err := Parse(t.Context(), filename, raw.Bytes())
	require(t, err)
	return d
}

func TestPresentationNotesUseTheirOwnRelationships(t *testing.T) {
	red := pictureBytes(t, color.RGBA{255, 0, 0, 255})
	blue := pictureBytes(t, color.RGBA{0, 0, 255, 255})
	d := openXML(t, "操作步骤.pptx", map[string]string{
		"ppt/presentation.xml":             `<presentation xmlns:r="urn:rels"><sldIdLst><sldId id="8" r:id="slide8"/><sldId id="2" r:id="slide2"/></sldIdLst></presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships><Relationship Id="slide2" Target="slides/2.xml"/><Relationship Id="slide8" Target="slides/8.xml"/></Relationships>`,
		"ppt/slides/8.xml":                 `<slide xmlns:r="urn:rels"><p><t>第一步</t><blip r:embed="img"/></p></slide>`,
		"ppt/slides/2.xml":                 `<slide><p><t>第二步</t></p></slide>`,
		"ppt/slides/_rels/8.xml.rels":      `<Relationships><Relationship Id="img" Target="../media/red.gif"/><Relationship Id="note" Target="../notesSlides/1.xml"/></Relationships>`,
		"ppt/notesSlides/1.xml":            `<note xmlns:r="urn:rels"><p><t>核对条件</t><blip r:embed="img"/></p></note>`,
		"ppt/notesSlides/_rels/1.xml.rels": `<Relationships><Relationship Id="img" Target="../media/blue.gif"/></Relationships>`,
		"ppt/media/red.gif":                string(red), "ppt/media/blue.gif": string(blue),
	})
	if len(d.Parts) != 2 || d.Parts[0] != (Part{"第一步\n演讲者备注 · 核对条件", "slide=1"}) ||
		d.Parts[1] != (Part{"第二步", "slide=2"}) {
		t.Fatalf("slide order or notes missing: %+v", d.Parts)
	}
	if len(d.Images) != 2 || d.Images[0].At != 1 || d.Images[1].At != 1 ||
		!bytes.Equal(d.Images[0].Bytes, red) || !bytes.Equal(d.Images[1].Bytes, blue) {
		t.Fatal("slide and note images lost or conflated")
	}
}

func TestWordParagraphAndDrawing(t *testing.T) {
	raw := pictureBytes(t, color.Black)
	d := openXML(t, "手册.docx", map[string]string{
		"word/document.xml":            `<document xmlns:r="urn:rels"><p><t>错误 </t><t>ERR_09</t></p><p><imagedata r:id="pic"/></p></document>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="pic" Target="media/one.gif"/></Relationships>`,
		"word/media/one.gif":           string(raw),
	})
	if len(d.Parts) != 2 || d.Parts[0].Text != "错误 ERR_09" || d.Parts[1].Locator != "paragraph=2" ||
		len(d.Images) != 1 || d.Images[0].At != 2 || !bytes.Equal(d.Images[0].Bytes, raw) {
		t.Fatal(d)
	}
}

func TestSpreadsheetCellOwnsItsMedia(t *testing.T) {
	book := excelize.NewFile()
	defer func() { _ = book.Close() }()
	const sheet = "Sheet1"
	raw := pictureBytes(t, color.Black)
	require(t, book.SetCellStr(sheet, "A2", "名称"))
	for _, cell := range []string{"C2", "D5"} {
		require(t, book.AddPictureFromBytes(sheet, cell, &excelize.Picture{Extension: ".gif", File: raw}))
	}
	buf, err := book.WriteToBuffer()
	require(t, err)
	d, err := Parse(t.Context(), "报表.xlsx", buf.Bytes())
	require(t, err)
	if len(d.Images) != 2 {
		t.Fatalf("missing cell images: %+v", d.Parts)
	}
	for i, cell := range []string{"C2", "D5"} {
		img := d.Images[i]
		part := d.Parts[img.At-1]
		locate := func(key string) string { return Locate(part.Text, part.Locator, "#sheet=Sheet1&"+key) }
		if !bytes.Equal(img.Bytes, raw) || locate("cell="+cell) != cell+"=插图" ||
			locate("row="+cell[1:]) == "" || locate("cell=A2") != "" || locate("row=1") != "" {
			t.Fatalf("wrong cell for %s: %+v", cell, part)
		}
	}
	if !strings.Contains(d.Parts[0].Text, "A2=名称") {
		t.Fatal("drawing replaced data row")
	}
}

func TestWordSectionsAndHyperlinksRemainDistinct(t *testing.T) {
	image := pictureBytes(t, color.Black)
	d := openXML(t, "技术中心.docx", map[string]string{
		"word/document.xml":            `<document xmlns:r="urn:rel"><p><t>查阅 </t><hyperlink r:id="manual"><r><t>新版手册</t></r></hyperlink></p><p><hyperlink r:id="unsafe"><t>仅保留文字</t></hyperlink></p><sectPr><headerReference r:id="head"/><footerReference r:id="foot"/><headerReference r:id="head"/></sectPr></document>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="head" Target="header1.xml"/><Relationship Id="foot" Target="footer1.xml"/><Relationship Id="old" Target="header2.xml"/><Relationship Id="manual" Type="urn:rel/hyperlink" Target="https://docs.example.org/guide" TargetMode="External"/><Relationship Id="unsafe" Type="urn:rel/hyperlink" Target="javascript:bad" TargetMode="External"/></Relationships>`,
		"word/header1.xml":             `<hdr xmlns:r="urn:rel"><p><t>产品技术中心</t><blip r:embed="logo"/></p></hdr>`,
		"word/_rels/header1.xml.rels":  `<Relationships><Relationship Id="logo" Target="media/logo.gif"/></Relationships>`,
		"word/media/logo.gif":          string(image),
		"word/header2.xml":             `<hdr><p><t>未引用的旧页眉</t></p></hdr>`,
		"word/footer1.xml":             `<ftr><p><t>操作步骤</t></p></ftr>`,
	})
	want := []Part{
		{"查阅 新版手册 (https://docs.example.org/guide)", "paragraph=1"},
		{"仅保留文字", "paragraph=2"},
		{"页眉 · 产品技术中心", "section=header1&paragraph=1"},
		{"页脚 · 操作步骤", "section=footer1&paragraph=1"},
	}
	if len(d.Parts) != len(want) || len(d.Images) != 1 || d.Images[0].At != 3 || !bytes.Equal(d.Images[0].Bytes, image) {
		t.Fatal(d)
	}
	for i, p := range want {
		if d.Parts[i] != p {
			t.Fatal(d.Parts)
		}
	}
}

func TestPresentationLinkAndSlideNumberField(t *testing.T) {
	d := openXML(t, "手册.pptx", map[string]string{
		"ppt/presentation.xml":            `<presentation xmlns:r="urn:rel"><sldId r:id="slide"/></presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="slide" Target="slides/1.xml"/></Relationships>`,
		"ppt/slides/1.xml":                `<slide xmlns:r="urn:rel"><p><r><rPr><hlinkClick r:id="guide"/></rPr><t>链接</t></r></p><p><fld type="slidenum"><t>&lt;number&gt;</t></fld></p></slide>`,
		"ppt/slides/_rels/1.xml.rels":     `<Relationships><Relationship Id="guide" Type="urn:rel/hyperlink" TargetMode="External" Target="https://docs.example.org/step"/></Relationships>`,
	})
	if len(d.Parts) != 1 || d.Parts[0] != (Part{"链接 (https://docs.example.org/step)", "slide=1"}) {
		t.Fatal(d)
	}
}

func TestSlideNormalizesBodySpacingAndUniqueOrderedNotes(t *testing.T) {
	d := openXML(t, "steps.pptx", map[string]string{
		"ppt/presentation.xml":            `<presentation xmlns:r="urn:rel"><sldId r:id="s"/></presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="s" Target="slides/1.xml"/></Relationships>`,
		"ppt/slides/1.xml":                "<slide><p><t>A</t></p><p/><p><t>B</t></p></slide>",
		"ppt/slides/_rels/1.xml.rels":     `<Relationships><Relationship Id="b" Target="../notesSlides/2.xml"/><Relationship Id="a" Target="../notesSlides/1.xml"/><Relationship Id="copy" Target="../notesSlides/1.xml"/></Relationships>`,
		"ppt/notesSlides/1.xml":           "<note><p/><p><t>C</t></p></note>",
		"ppt/notesSlides/2.xml":           "<note><p><t>D</t></p></note>",
	})
	if len(d.Parts) != 1 || d.Parts[0].Text != "A\nB\n演讲者备注 · C\n演讲者备注 · D" {
		t.Fatalf("unexpected slide: %+v", d.Parts)
	}
}
