package ingest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Only fixed local parsers are invoked. Files never supply an executable,
// a path, a command line or an arbitrary destination.
type boundedOutput struct{ buffer bytes.Buffer }

func (b *boundedOutput) Bytes() []byte { return b.buffer.Bytes() }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > maxExpanded {
		return 0, errLimit
	}
	return b.buffer.Write(p)
}
func runParser(ctx context.Context, raw []byte, cmd *exec.Cmd) ([]byte, error) {
	var out boundedOutput
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("文档解析超时")
		}
		return nil, fmt.Errorf("%s 解析失败，请检查组件、文件格式与加密状态", filepath.Base(cmd.Path))
	}
	return out.Bytes(), nil
}

// A file-producing parser owns its working directory until all bounded
// reads finish. Cleanup also runs on process failure and cancellation.
func withParserDir(ctx context.Context, cmd *exec.Cmd, run func(string) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "wiki-"+filepath.Base(cmd.Path)+"-")
	if err != nil {
		return err
	}
	defer func() {
		if cleanup := os.RemoveAll(dir); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
	}()
	cmd.Dir = dir
	return run(dir)
}

// An earlier request or refresh deadline always takes precedence.
func parserTimeout(key string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(key)))
	if err != nil || d <= 0 || d > 5*time.Minute {
		return fallback
	}
	return d
}

func legacyOffice(parent context.Context, name string, raw []byte, d *Document) error {
	ctx, cancel := context.WithTimeout(parent, parserTimeout("WIKI_OFFICE_TIMEOUT", 30*time.Second))
	defer cancel()
	ext, typ := "doc", "application/msword"
	if strings.EqualFold(filepath.Ext(name), ".ppt") {
		ext, typ = "ppt", legacySlidesType
	}
	converted, err := convertOffice(ctx, raw, ext, ext+"x")
	if err != nil {
		return err
	}
	if err = office(ctx, name, converted, d); err != nil {
		return err
	}
	d.MIME = typ
	return nil
}

// Only fixed in-process extensions and filters reach the converter.
// Use a fresh, private profile, temporary files and home for every call.
func convertOffice(ctx context.Context, raw []byte, ext, filter string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "soffice", "--headless", "--norestore")
	var converted []byte
	err := withParserDir(ctx, cmd, func(dir string) error {
		filename := "original." + ext
		if err := os.WriteFile(filepath.Join(dir, filename), raw, 0600); err != nil {
			return err
		}
		profile := (&url.URL{Scheme: "file", Path: filepath.Join(dir, "profile")}).String()
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir, "LANG=C.UTF-8", "SAL_USE_VCLPLUGIN=svp"}
		cmd.Args = append(cmd.Args, "-env:UserInstallation="+profile, "--convert-to", filter, "--outdir", ".", filename)
		if _, err := runParser(ctx, nil, cmd); err != nil {
			return err
		}
		target, _, _ := strings.Cut(filter, ":")
		var err error
		if converted, err = readLimitedFile(dir, "original."+target); err != nil {
			return errors.New("请确认已安装 LibreOffice，或上传 XML 格式的 Office 文档")
		}
		return nil
	})
	return converted, err
}

func readLimitedFile(dir, name string) ([]byte, error) {
	f, err := os.OpenInRoot(dir, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxFile || !info.Mode().IsRegular() {
		return nil, errLimit
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if len(data) > MaxFile {
		return nil, errLimit
	}
	return data, err
}
func pdfDocument(parent context.Context, _ string, raw []byte, d *Document) error {
	ctx, cancel := context.WithTimeout(parent, parserTimeout("WIKI_PDF_TIMEOUT", 90*time.Second))
	defer cancel()
	d.MIME = pdfType
	text, err := runParser(ctx, raw, exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "-", "-"))
	if err != nil {
		return err
	}
	pages := strings.Split(strings.TrimSuffix(string(text), "\f"), "\f")
	if len(pages) > 500 {
		return errLimit
	}
	listing, err := runParser(ctx, raw, exec.CommandContext(ctx, "pdfimages", "-list", "-"))
	if err != nil {
		return err
	}
	figures, err := imagePages(listing)
	if err != nil {
		return err
	}
	anchors := map[int]int{}
	for i, value := range pages {
		// Selectable headers, footers and watermarks don't imply a text
		// layer for the body. OCR raster-heavy pages once, not per picture.
		native := strings.TrimSpace(value) != ""
		if !native || figures.raster[i+1] >= 90000 {
			scan, err := recognize(ctx, raw, i+1, native)
			if err != nil {
				return err
			}
			value = combinePage(value, scan)
		}
		anchors[i+1] = d.add(value, fmt.Sprintf("page=%d", i+1))
	}
	return pdfFigures(ctx, raw, d, anchors, figures.pages)
}

type pdfMedia struct {
	pages  map[int]int
	raster map[int]int
}

func imagePages(raw []byte) (pdfMedia, error) {
	media := pdfMedia{pages: map[int]int{}, raster: map[int]int{}}
	pixels := 0
	for line := range strings.SplitSeq(string(raw), "\n") {
		row := strings.Fields(line)
		if len(row) < 5 {
			continue
		}
		page, err := strconv.Atoi(row[0])
		if err != nil {
			continue
		}
		id, _ := strconv.Atoi(row[1])
		w, _ := strconv.Atoi(row[3])
		h, _ := strconv.Atoi(row[4])
		if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
			return media, errLimit
		}
		pixels += w * h
		if pixels > 40<<20 || id >= 128 {
			return media, errLimit
		}
		if row[2] == "image" {
			media.pages[id] = page
			media.raster[page] += w * h
		}
	}
	return media, nil
}

func pdfFigures(ctx context.Context, raw []byte, d *Document, anchors, pages map[int]int) error {
	if len(pages) == 0 {
		return nil
	}
	cmd := exec.CommandContext(ctx, "pdfimages", "-png", "-j", "-", "img")
	return withParserDir(ctx, cmd, func(dir string) error {
		if _, err := runParser(ctx, raw, cmd); err != nil {
			return err
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, f := range files {
			var id int
			if _, err = fmt.Sscanf(f.Name(), "img-%d", &id); err != nil || pages[id] == 0 {
				continue
			}
			data, err := readLimitedFile(dir, f.Name())
			if err != nil {
				return err
			}
			page := pages[id]
			if anchors[page] == 0 {
				anchors[page] = d.add("页面插图", fmt.Sprintf("page=%d", page))
			}
			d.picture(anchors[page], data)
		}
		return nil
	})
}
