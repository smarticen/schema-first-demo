package ingest

import (
	"github.com/xuri/excelize/v2"
	"net/url"
	"strings"
	"testing"
)

func TestWorksheetMergesUncalculatedFormulasAndHyperlinks(t *testing.T) {
	book := excelize.NewFile()
	defer func() { _ = book.Close() }()
	const sheet = "上海 & 北京"
	require(t, book.SetSheetName("Sheet1", sheet))
	require(t, book.SetCellStr(sheet, "A1", "合并标题"))
	require(t, book.MergeCell(sheet, "A1", "B2"))
	require(t, book.SetCellStr(sheet, "C1", "支持文档"))
	require(t, book.SetCellHyperLink(sheet, "C1", "https://docs.example.org/guide#part", "External"))
	require(t, book.SetCellFormula(sheet, "D1", "SUM(A3:B3)"))
	require(t, book.SetCellStr(sheet, "A3", "23"))
	require(t, book.SetCellStr(sheet, "B3", "59"))
	require(t, book.SetCellStr(sheet, "D3", "使用说明"))
	require(t, book.SetCellHyperLink(sheet, "D3", "javascript:bad", "External"))
	_, err := book.NewSheet("广州")
	require(t, err)
	require(t, book.SetCellStr("广州", "B2", "另一工作表"))
	src, err := book.WriteToBuffer()
	require(t, err)
	d, err := Parse(t.Context(), "报表.xlsx", src.Bytes())
	require(t, err)
	prefix := "#sheet=" + url.QueryEscape(sheet)
	for suffix, want := range map[string]string{
		"&cell=B2":     "A1=合并标题",
		"&range=A1:B2": "A1=合并标题",
		"&cell=C1":     "C1=支持文档 (https://docs.example.org/guide#part)",
		"&cell=D1":     "D1=公式 =SUM(A3:B3)",
		"&cell=D3":     "D3=使用说明",
		"&range=A3:B3": "A3=23\tB3=59",
		"&cell=Z2":     "",
	} {
		var got []string
		for _, part := range d.Parts {
			s := Locate(part.Text, part.Locator, prefix+suffix)
			if s != "" {
				got = append(got, s)
			}
		}
		if strings.Join(got, "\n") != want {
			t.Errorf("query %s: got %q, want %q (%+v)", suffix, got, want, d.Parts)
		}
	}
}
