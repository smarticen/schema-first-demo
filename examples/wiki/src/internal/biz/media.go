package biz

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var linkKey = []byte(rand.Text())

func signature(values url.Values) string {
	mac := hmac.New(sha256.New, linkKey)
	mac.Write([]byte(values.Encode()))
	return hex.EncodeToString(mac.Sum(nil))
}
func SignedLink(space string, snap Snapshot, kind string) string {
	values := url.Values{"space": {space}, "id": {snap.ID}, "version": {snap.Cursor}, "kind": {kind}, "expires": {strconv.FormatInt(time.Now().Add(5*time.Minute).Unix(), 10)}}
	values.Set("signature", signature(values))
	return "/downloads?" + values.Encode()
}
func ValidLink(values url.Values) bool {
	expires, err := strconv.ParseInt(values.Get("expires"), 10, 64)
	provided := values.Get("signature")
	values.Del("signature")
	return err == nil && expires > time.Now().Unix() && hmac.Equal([]byte(provided), []byte(signature(values)))
}
func (snap Snapshot) MediaType() string {
	header, _, _ := strings.Cut(snap.Asset, ";")
	return strings.TrimPrefix(header, "data:")
}
func (snap Snapshot) Image() ([]byte, error) {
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
func (snap Snapshot) Vector() ([]float64, error) {
	body, err := snap.Image()
	if err != nil {
		return nil, err
	}
	bounds, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || bounds.Width > 4096 || bounds.Height > 4096 {
		return nil, invalid("请使用不超过 4096 像素的 PNG、JPEG 或 GIF")
	}
	picture, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, invalid("无法读取图片")
	}
	values := make([]float64, 0, 768)
	for row := range 16 {
		for column := range 16 {
			red, green, blue, _ := picture.At((2*column+1)*bounds.Width/32, (2*row+1)*bounds.Height/32).RGBA()
			values = append(values, float64(red)/65535, float64(green)/65535, float64(blue)/65535)
		}
	}
	return values, nil
}
func Similarity(left, right []float64) float64 {
	if len(left) == 0 || len(left) != len(right) {
		return 0
	}
	var sum float64
	for index, value := range left {
		delta := value - right[index]
		sum += delta * delta
	}
	return 1 - math.Sqrt(sum/float64(len(left)))
}
