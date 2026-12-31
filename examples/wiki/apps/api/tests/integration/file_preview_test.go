package integration

import (
	"bytes"
	"fmt"
	"image/png"
	"net/url"
	"os/exec"
	"testing"

	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	"example.com/wiki/internal/biz"
)

// A portrait page followed by a landscape page. Rendering page one
// regardless of the selected immutable anchor would change the aspect.
func previewPDF() []byte {
	stream := func(label string) string {
		s := "BT /F1 20 Tf 40 70 Td (" + label + ") Tj ET\n"
		return fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(s), s)
	}
	page := "<< /Type /Page /Parent 2 0 R /Resources << /Font << /F1 5 0 R >> >> "
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 2 /Kids [3 0 R 4 0 R] >>",
		page + "/MediaBox [0 0 400 600] /Contents 6 0 R >>",
		page + "/MediaBox [0 0 600 400] /Contents 7 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		stream("Original one"), stream("Original two"),
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := pdf.Len()
	pdf.WriteString("xref\n0 8\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 8 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return pdf.Bytes()
}

func TestVersionedFilePreview(t *testing.T) {
	for _, bin := range []string{"pdftotext", "pdfimages", "pdftoppm"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("install Poppler for file rendering")
		}
	}
	s := example(t)
	doc, err := s.work.UploadDocument(t.Context(), &wiki.UploadDocumentRequest{SpaceId: s.space, Filename: "手册.pdf", Content: previewPDF()})
	checkCall(t, err)
	file, err := s.work.GetRawFile(t.Context(), &retrieve.GetRawFileRequest{SpaceId: s.space, FileId: doc.Id, Version: doc.Version})
	checkCall(t, err)
	if len(file.Locations) != 2 || file.Locations[1].Locator != "page=2" {
		t.Fatal(file)
	}
	u, err := url.Parse(file.Locations[1].PreviewUrl)
	checkCall(t, err)
	v := u.Query()
	if v.Get("version") != doc.Version || v.Get("anchor") != "p2" || v.Get("id") != doc.Id {
		t.Fatal(u)
	}
	_, token, err := s.work.Issue(t.Context(), s.space, "preview", []string{"retrieval:read"})
	checkCall(t, err)
	ctx, err := s.work.AuthorizeDownload(t.Context(), v, "", "Bearer "+token)
	checkCall(t, err)
	body, name, kind, err := s.work.Download(ctx, v)
	checkCall(t, err)
	dims, err := png.DecodeConfig(bytes.NewReader(body))
	checkCall(t, err)
	if name != "" || kind != "image/png" || dims.Width <= dims.Height || dims.Width > 1440 {
		t.Fatal(name, kind, dims)
	}
	other := u.Query()
	other.Set("anchor", "p1")
	if _, _, _, err = s.work.Download(ctx, other); err == nil {
		t.Fatal("preview grant retargeted")
	}
	other.Set("share", "abc")
	if biz.ValidLink(other) {
		t.Fatal("public image share accepted as a document preview")
	}
	_, err = s.work.SaveItem(t.Context(), s.space, biz.LibraryItem{ID: doc.Id}, true, nil)
	checkCall(t, err)
	if _, _, _, err = s.work.Download(ctx, v); err == nil {
		t.Fatal("in-flight preview survived withdrawal")
	}
	fresh, err := s.work.AuthorizeDownload(t.Context(), v, "", "Bearer "+token)
	if err == nil {
		if _, _, _, err = s.work.Download(fresh, v); err == nil {
			t.Fatal("withdrawn page was rendered again")
		}
	}
}
