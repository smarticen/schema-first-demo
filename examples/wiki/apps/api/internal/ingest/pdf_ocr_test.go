package ingest

import (
	"errors"
	"testing"
)

func TestPDFRasterAndMixedText(t *testing.T) {
	media, err := imagePages([]byte(`page   num  type   width height color
   1   0 image     1200   760  rgb
   1   1 smask     1200   760  gray
   2   2 image       60    40  rgb`))
	require(t, err)
	if media.raster[1] != 1200*760 || media.raster[2] != 60*40 || media.pages[1] != 0 || media.pages[2] != 2 {
		t.Fatal(media)
	}
	for _, line := range []string{"1 128 image 1 1", "1 0 image 9000 1"} {
		if _, err = imagePages([]byte(line)); !errors.Is(err, errLimit) {
			t.Fatal(err)
		}
	}
	const native = "NATIVE_HEADER_794\n列 A      列 B\n\nPAGE_ONE"
	const read = "NATIVE_HEADER_794\n列A 列B\n产品技术中心\n故障排查记录\npage_one"
	if got := combinePage(native, read); got != native+"\n产品技术中心\n故障排查记录" {
		t.Fatalf("native text replaced or duplicated %q", got)
	}
	if got := combinePage("  \n", read); got != read {
		t.Fatal(got)
	}
}

func TestOCRConfidenceUsesWords(t *testing.T) {
	const lines = "level\tpage_num\n1\t1\t0\t0\t0\t0\t0\t0\t900\t570\t-1\t\n" +
		"5\t1\t1\t1\t1\t1\t71\t97\t147\t57\t90.0\t产品\n" +
		"5\t1\t1\t1\t1\t2\t221\t97\t70\t57\t60.0\t甲\n"
	if score := wordConfidence(lines); score != 80 {
		t.Fatal(score)
	}
}
