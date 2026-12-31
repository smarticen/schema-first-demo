package ingest

import "testing"

func TestPreviewLocatorFormat(t *testing.T) {
	for _, tt := range []struct {
		mime, locator string
		n             int
	}{
		{pdfType, "page=2", 2}, {slidesType, "slide=3", 3}, {legacySlidesType, "slide=1", 1},
		{pdfType, "slide=2", 0}, {pdfType, "page=02", 0}, {slidesType, "slide=1&slide=2", 0},
		{"text/html", "page=1", 0}, {pdfType, "2", 0}, {legacySlidesType, "slide=-1", 0},
	} {
		if PreviewNumber(tt.mime, tt.locator) != tt.n {
			t.Errorf("bad page: %+v", tt)
		}
	}
}
