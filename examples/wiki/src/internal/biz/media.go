package biz

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"net/http"
	"net/url"
	"strings"

	"github.com/gen2brain/webp"
)

// The identifier is durable, not a bearer credential. Authorization is
// checked on every request, including HEAD and byte range requests.
func SignedLink(space string, snap Snapshot, kind string) string {
	return "/downloads?" + url.Values{"space": {space}, "id": {snap.ID}, "version": {snap.Cursor}, "kind": {kind}}.Encode()
}
func ValidLink(values url.Values) bool {
	for _, key := range []string{"space", "id", "version", "kind"} {
		if len(values[key]) != 1 || values.Get(key) == "" {
			return false
		}
	}
	switch values.Get("kind") {
	case "asset", "file", "poster":
		return true
	case "preview":
		return !values.Has("share") && len(values["anchor"]) == 1 && canonicalPage(values.Get("anchor"))
	}
	return false
}
func (snap Snapshot) MediaType() string {
	header, _, _ := strings.Cut(snap.Asset, ";")
	return strings.TrimPrefix(header, "data:")
}
func (snap Snapshot) Image() ([]byte, error) {
	if len(snap.Asset) > 12<<20 {
		return nil, invalid("图片超过 9 MiB")
	}
	_, encoded, _ := strings.Cut(snap.Asset, ";base64,")
	body, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || http.DetectContentType(body) != snap.MediaType() {
		return nil, invalid("无效图片")
	}
	switch snap.MediaType() {
	case "image/png", "image/gif", "image/jpeg", "image/webp":
		return body, nil
	}
	return nil, invalid("请使用 PNG、GIF、JPEG 或 WebP")
}
func validCanvas(bounds image.Config) bool {
	return bounds.Width >= 1 && bounds.Height >= 1 && bounds.Width <= 4096 && bounds.Height <= 4096
}
func (snap Snapshot) frames() ([]image.Image, error) {
	body, err := snap.Image()
	if err != nil {
		return nil, err
	}
	bounds, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || !validCanvas(bounds) {
		return nil, invalid("图片解码失败或尺寸超过 4096 像素")
	}
	maxFrames := min(512, (40<<20)/(bounds.Width*bounds.Height))
	switch snap.MediaType() {
	case "image/gif":
		return gifFrames(body, maxFrames)
	case "image/webp":
		if !webpWithinLimit(body, maxFrames) {
			return nil, invalid("WebP 无效或动图过大")
		}
		anim, err := webp.DecodeAll(bytes.NewReader(body))
		if err != nil || len(anim.Image) == 0 {
			return nil, invalid("无法读取 WebP")
		}
		return keyframes(anim.Image), nil
	}
	picture, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, invalid("无法读取图片")
	}
	return []image.Image{picture}, nil
}

// Limit the number of decoded canvas pixels before allocating frame buffers.
func webpWithinLimit(data []byte, left int) bool {
	if len(data) < 12 {
		return false
	}
	for offset := 12; offset+8 <= len(data); {
		if string(data[offset:offset+4]) == "ANMF" {
			left--
		}
		n := int(binary.LittleEndian.Uint32(data[offset+4:]))
		if n < 0 || n > len(data)-offset-8 || left < 0 {
			return false
		}
		offset += 8 + n + (n & 1)
	}
	return true
}
func gifWithinLimit(data []byte, left int) bool {
	if len(data) < 13 {
		return false
	}
	for offset := 13 + paletteSize(data[10]); offset < len(data); {
		tag := data[offset]
		offset++
		switch tag {
		case 0x3b:
			return true
		case 0x21:
			offset++
		case 0x2c:
			left--
			if offset+9 > len(data) || left < 0 {
				return false
			}
			offset += 10 + paletteSize(data[offset+8])
		default:
			return false
		}
		for offset < len(data) {
			length := int(data[offset])
			offset += length + 1
			if length == 0 {
				break
			}
		}
	}
	return false
}
func paletteSize(flags byte) int {
	if flags&128 == 0 {
		return 0
	}
	return 3 << (1 + (flags & 7))
}

func gifFrames(body []byte, limit int) ([]image.Image, error) {
	if !gifWithinLimit(body, limit) {
		return nil, invalid("GIF 无效或动图过大")
	}
	anim, err := gif.DecodeAll(bytes.NewReader(body))
	if err != nil || len(anim.Image) == 0 {
		return nil, invalid("无法读取 GIF")
	}
	canvas := image.NewRGBA(image.Rect(0, 0, anim.Config.Width, anim.Config.Height))
	var frames []image.Image
	for i, img := range anim.Image {
		rect := img.Bounds()
		var before *image.RGBA
		if anim.Disposal[i] == gif.DisposalPrevious {
			before = copyCanvas(canvas)
		}
		draw.Draw(canvas, rect, img, rect.Min, draw.Over)
		if i == 0 || i == len(anim.Image)/2 || i == len(anim.Image)-1 {
			frames = append(frames, copyCanvas(canvas))
		}
		switch anim.Disposal[i] {
		case gif.DisposalBackground:
			draw.Draw(canvas, rect, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = before
		}
	}
	return frames, nil
}
func copyCanvas(src *image.RGBA) *image.RGBA {
	return &image.RGBA{Pix: bytes.Clone(src.Pix), Stride: src.Stride, Rect: src.Rect}
}
func keyframes(images []image.Image) []image.Image {
	if len(images) <= 3 {
		return images
	}
	return []image.Image{images[0], images[len(images)/2], images[len(images)-1]}
}
func (snap Snapshot) Animated() (bool, error) {
	if snap.MediaType() != "image/webp" && snap.MediaType() != "image/gif" {
		return false, nil
	}
	frames, err := snap.frames()
	return len(frames) > 1, err
}

func (snap Snapshot) Poster() ([]byte, error) {
	frames, err := snap.frames()
	if err != nil {
		return nil, err
	}
	return pngBytes(frames[0])
}
func pngBytes(picture image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := png.Encode(&buf, picture)
	return buf.Bytes(), err
}

const imageDimensions = 16 * 16 * 3

func (snap Snapshot) Vector() ([]float64, error) {
	frames, err := snap.frames()
	if err != nil {
		return nil, err
	}
	return imageVector(frames), nil
}

func imageVector(frames []image.Image) []float64 {
	values := make([]float64, 0, len(frames)*imageDimensions)
	for _, picture := range frames {
		bounds := picture.Bounds()
		for row := range 16 {
			for column := range 16 {
				red, green, blue, _ := picture.At(bounds.Min.X+(2*column+1)*bounds.Dx()/32, bounds.Min.Y+(2*row+1)*bounds.Dy()/32).RGBA()
				values = append(values, float64(red)/65535, float64(green)/65535, float64(blue)/65535)
			}
		}
	}
	return values
}
func Similarity(left, right []float64) float64 {
	var best float64
	for i := 0; i+imageDimensions <= len(left); i += imageDimensions {
		for j := 0; j+imageDimensions <= len(right); j += imageDimensions {
			var sum float64
			for n := range imageDimensions {
				delta := left[i+n] - right[j+n]
				sum += delta * delta
			}
			best = max(best, 1-math.Sqrt(sum/imageDimensions))
		}
	}
	return best
}
