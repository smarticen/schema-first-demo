package ingest

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	pdfType          = "application/pdf"
	slidesType       = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	legacySlidesType = "application/vnd.ms-powerpoint"
	// Without hidden slides, all later page numbers would be shifted.
	slidesFilter = `pdf:impress_pdf_Export:{"ExportHiddenSlides":{"type":"boolean","value":"true"},"ExportNotesPages":{"type":"boolean","value":"false"}}`
)

var previewLocators = map[string]string{
	pdfType: "page=", slidesType: "slide=", legacySlidesType: "slide=",
}

// Only a canonical locator emitted for this format may be rendered.
func PreviewNumber(mime, locator string) int {
	prefix := previewLocators[mime]
	if prefix == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(locator, prefix))
	if err != nil || n < 1 || n > maxParts || locator != prefix+strconv.Itoa(n) {
		return 0
	}
	return n
}

var previewSlots = make(chan struct{}, 1)

// Render only immutable file bytes. Never return active file content to
// an inline frame. Reject an unexpected number of exported slide pages.
func Preview(parent context.Context, raw []byte, mime, locator string) ([]byte, error) {
	n := PreviewNumber(mime, locator)
	if len(raw) == 0 || len(raw) > MaxFile || n == 0 {
		return nil, errLimit
	}
	ctx, cancel := context.WithTimeout(parent, parserTimeout("WIKI_PREVIEW_TIMEOUT", 90*time.Second))
	defer cancel()
	select {
	case previewSlots <- struct{}{}:
		defer func() { <-previewSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if mime != pdfType {
		var err error
		if raw, err = previewSlides(ctx, raw, mime); err != nil {
			return nil, err
		}
	}
	return previewImage(ctx, raw, n)
}

func previewImage(ctx context.Context, raw []byte, n int) ([]byte, error) {
	picture, err := renderPDF(ctx, raw, n, "1440")
	if err != nil {
		return nil, err
	}
	dims, err := png.DecodeConfig(bytes.NewReader(picture))
	if err != nil || dims.Width > 1440 || dims.Height > 1440 || len(picture) > MaxFile {
		return nil, errLimit
	}
	return picture, ctx.Err()
}

func previewSlides(ctx context.Context, raw []byte, mime string) ([]byte, error) {
	if mime == legacySlidesType {
		var err error
		if raw, err = convertOffice(ctx, raw, "ppt", "pptx"); err != nil {
			return nil, err
		}
	}
	archive, err := openOffice(raw)
	if err != nil {
		return nil, err
	}
	order, err := archive.slideOrder(ctx)
	if err != nil || len(order) == 0 || len(order) > maxParts {
		return nil, errLimit
	}
	pdf, err := convertOffice(ctx, raw, "pptx", slidesFilter)
	if err != nil {
		return nil, err
	}
	pages, err := runParser(ctx, pdf, exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-", "-"))
	if err != nil {
		return nil, err
	}
	if bytes.Count(pages, []byte{'\f'}) != len(order) {
		return nil, errors.New("预览页与原文顺序无法核实")
	}
	return pdf, nil
}
