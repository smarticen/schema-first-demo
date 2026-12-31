package ingest

import (
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var languages = regexp.MustCompile("^[a-zA-Z0-9_]+([+][a-zA-Z0-9_]+)*$")

type recognition struct {
	text  string
	score float64
}

// Use the text file to retain Tesseract's original CJK segmentation and
// the TSV only for model confidence. No confidence becomes a source fact.
func recognize(ctx context.Context, pdf []byte, n int, mixed bool) (string, error) {
	if n < 1 || n > 500 {
		return "", errLimit
	}
	lang := cmp.Or(os.Getenv("WIKI_OCR_LANG"), "eng")
	if !languages.MatchString(lang) {
		return "", errors.New("请检查文字识别语言设置")
	}
	var layer textLayer
	if mixed {
		var err error
		if layer, err = nativeLayer(ctx, pdf, n); err != nil {
			return "", err
		}
	}
	// Keep a smaller rendering only if confidence improves without
	// silently dropping most of the page.
	var result recognition
	for pass, size := range []string{"1800", "900"} {
		next, err := layer.readScan(ctx, pdf, n, lang, size)
		if err != nil {
			return "", err
		}
		if pass == 0 || next.score > result.score && utf8.RuneCountInString(next.text)*2 >= utf8.RuneCountInString(result.text) {
			result = next
		}
		if result.score >= 80 {
			break
		}
	}
	return result.text, nil
}

func renderPDF(ctx context.Context, pdf []byte, n int, size string) ([]byte, error) {
	page := strconv.Itoa(n)
	render := exec.CommandContext(ctx, "pdftoppm", "-png", "-singlefile", "-scale-to")
	render.Args = append(render.Args, size, "-f", page, "-l", page, "-")
	return runParser(ctx, pdf, render)
}

func (layer textLayer) readScan(ctx context.Context, pdf []byte, n int, lang, size string) (recognition, error) {
	img, err := renderPDF(ctx, pdf, n, size)
	if err != nil {
		return recognition{}, err
	}
	if img, err = layer.exclude(img); err != nil {
		return recognition{}, err
	}
	cmd := exec.CommandContext(ctx, "tesseract", "stdin", "page", "-l")
	cmd.Args = append(cmd.Args, lang, "-c", "tessedit_create_tsv=1", "-c", "tessedit_create_txt=1")
	cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	var result recognition
	err = withParserDir(ctx, cmd, func(dir string) error {
		if _, err := runParser(ctx, img, cmd); err != nil {
			return err
		}
		text, err := readLimitedFile(dir, "page.txt")
		if err != nil {
			return err
		}
		tsv, err := readLimitedFile(dir, "page.tsv")
		if err != nil {
			return err
		}
		result = recognition{strings.TrimSpace(string(text)), wordConfidence(string(tsv))}
		return nil
	})
	return result, err
}

func wordConfidence(tsv string) float64 {
	var sum, weight float64
	for line := range strings.SplitSeq(tsv, "\n") {
		cols := strings.SplitN(line, "\t", 12)
		if len(cols) != 12 || cols[0] != "5" {
			continue
		}
		score, err := strconv.ParseFloat(cols[10], 64)
		if err != nil || !(score >= 0 && score <= 100) {
			continue
		}
		n := float64(utf8.RuneCountInString(strings.TrimSpace(cols[11])))
		sum += score * n
		weight += n
	}
	if weight == 0 {
		return 0
	}
	return sum / weight
}

func lineKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

// Keep the original layout and identifiers verbatim. A page with a
// partial OCR layer should not receive duplicate lines or page numbers.
func combinePage(native, scan string) string {
	if strings.TrimSpace(native) == "" {
		return scan
	}
	seen := map[string]bool{"": true}
	for line := range strings.SplitSeq(native, "\n") {
		seen[lineKey(line)] = true
	}
	var out strings.Builder
	out.WriteString(strings.TrimRightFunc(native, unicode.IsSpace))
	for line := range strings.SplitSeq(scan, "\n") {
		if !seen[lineKey(line)] {
			out.WriteString("\n")
			out.WriteString(line)
		}
	}
	return out.String()
}
