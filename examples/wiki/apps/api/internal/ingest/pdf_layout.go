package ingest

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os/exec"
	"strconv"
)

type textLayer struct {
	Width  float64 `xml:"width,attr"`
	Height float64 `xml:"height,attr"`
	Words  []struct {
		X0 float64 `xml:"xMin,attr"`
		Y0 float64 `xml:"yMin,attr"`
		X1 float64 `xml:"xMax,attr"`
		Y1 float64 `xml:"yMax,attr"`
	} `xml:"word"`
}

// Ask the same Poppler installation for the exact regions represented
// by the selectable text. Never guess which of two similar identifiers
// is a duplicate; mask those pixels in the temporary OCR input only.
func nativeLayer(ctx context.Context, pdf []byte, n int) (textLayer, error) {
	page := strconv.Itoa(n)
	cmd := exec.CommandContext(ctx, "pdftotext", "-bbox", "-enc", "UTF-8")
	cmd.Args = append(cmd.Args, "-f", page, "-l", page, "-", "-")
	raw, err := runParser(ctx, pdf, cmd)
	if err != nil {
		return textLayer{}, err
	}
	var doc struct {
		Page textLayer `xml:"body>doc>page"`
	}
	if err = xml.Unmarshal(raw, &doc); err != nil || !(doc.Page.Width > 0 && doc.Page.Height > 0) {
		return textLayer{}, errors.New("无法核对扫描页的文字位置")
	}
	return doc.Page, nil
}

func (layer textLayer) exclude(raw []byte) ([]byte, error) {
	if len(layer.Words) == 0 {
		return raw, nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	box := img.Bounds()
	target := image.NewRGBA(box)
	draw.Draw(target, box, img, image.Point{}, draw.Src)
	dx, dy := float64(box.Dx())/layer.Width, float64(box.Dy())/layer.Height
	for _, word := range layer.Words {
		area := image.Rect(int(word.X0*dx), int(word.Y0*dy), int(math.Ceil(word.X1*dx)), int(math.Ceil(word.Y1*dy)))
		draw.Draw(target, area.Inset(-1).Intersect(box), image.White, image.Point{}, draw.Src)
	}
	var out boundedOutput
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err = enc.Encode(&out, target); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
