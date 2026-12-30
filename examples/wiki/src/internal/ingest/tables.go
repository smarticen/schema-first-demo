package ingest

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

func csvRows(ctx context.Context, name string, raw []byte, d *Document) error {
	if !utf8.Valid(raw) {
		return errors.New("CSV 须使用 UTF-8 编码")
	}
	d.MIME = "text/csv"
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte{239, 187, 191})))
	if strings.EqualFold(filepath.Ext(name), ".tsv") {
		r.Comma = '\t'
		d.MIME = "text/tab-separated-values"
	}
	r.FieldsPerRecord = -1
	for n := 1; ; n++ {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return errors.New("无法解析表格，请检查分隔符与引号")
		}
		if _, err = d.row(ctx, "", n, row); err != nil {
			return err
		}
	}
}

var flattenCell = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ")

func (d *Document) row(ctx context.Context, sheet string, n int, values []string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(values) == 0 {
		return 0, nil
	}
	if len(values) > 16384 || n > maxParts || d.size > MaxFile {
		return 0, errLimit
	}
	first, _ := excelize.CoordinatesToCellName(1, n)
	last, _ := excelize.CoordinatesToCellName(len(values), n)
	loc := fmt.Sprintf("row=%d", n)
	if sheet != "" {
		loc = "sheet=" + url.QueryEscape(sheet)
	}
	loc += "&range=" + first + ":" + last
	for i, v := range values {
		coord, _ := excelize.CoordinatesToCellName(i+1, n)
		values[i] = coord + "=" + flattenCell.Replace(v)
	}
	return d.add(strings.Join(values, "\t"), loc), nil
}

func spreadsheet(ctx context.Context, _ string, raw []byte, d *Document) error {
	d.MIME = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	book, err := excelize.OpenReader(bytes.NewReader(raw), excelize.Options{UnzipSizeLimit: maxExpanded, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		return errors.New("无法解析电子表格，请检查加密、损坏或解压大小")
	}
	defer func() { _ = book.Close() }()
	for _, sheet := range book.GetSheetList() {
		if err := sheetRows(ctx, sheet, book, d); err != nil {
			return err
		}
	}
	return nil
}
func sheetRows(ctx context.Context, sheet string, book *excelize.File, d *Document) error {
	info, err := sheetDetails(book, sheet)
	if err != nil {
		return err
	}
	rows, err := book.Rows(sheet)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for n := 1; rows.Next(); n++ {
		if n > maxParts {
			return errLimit
		}
		values, err := rows.Columns()
		if err != nil {
			return err
		}
		merges, err := info.details(n, values)
		if err != nil {
			return err
		}
		pos, err := d.row(ctx, sheet, n, values)
		if err != nil {
			return err
		}
		if pos > 0 {
			d.Parts[pos-1].Locator += merges
		}
	}
	if err = rows.Error(); err != nil {
		return err
	}
	return sheetMedia(sheet, book, d)
}
func sheetMedia(sheet string, book *excelize.File, d *Document) error {
	cells, err := book.GetPictureCells(sheet)
	if err != nil {
		return err
	}
	slices.Sort(cells)
	for _, cell := range slices.Compact(cells) {
		pictures, err := book.GetPictures(sheet, cell)
		if err != nil {
			return err
		}
		if len(pictures) == 0 {
			continue
		}
		// A picture can sit outside the row's last data cell. Its own
		// occurrence prevents a citation of an adjacent cell from acquiring it.
		at := d.add(cell+"=插图", "sheet="+url.QueryEscape(sheet)+"&range="+cell)
		if at == 0 {
			return errLimit
		}
		for _, pic := range pictures {
			d.picture(at, pic.File)
		}
	}
	return nil
}
