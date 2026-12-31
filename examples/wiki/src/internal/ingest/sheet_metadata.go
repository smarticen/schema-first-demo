package ingest

import (
	"strings"

	"github.com/xuri/excelize/v2"
)

// Excelize's streaming row reader returns the cached display value. A
// missing cache is distinct from a formula that has been evaluated. Keep
// the expression as literal data; never calculate it or follow external
// references while ingesting an untrusted workbook.
type sheetInfo struct {
	book   *excelize.File
	name   string
	merged map[string]string
	links  map[string]string
}

func sheetDetails(book *excelize.File, sheet string) (sheetInfo, error) {
	info := sheetInfo{book: book, name: sheet, merged: map[string]string{}, links: map[string]string{}}
	areas, err := book.GetMergeCells(sheet, true)
	if err != nil {
		return info, err
	}
	for _, area := range areas {
		start, end := area.GetStartAxis(), area.GetEndAxis()
		info.merged[start] = start + ":" + end
	}
	cells, err := book.GetHyperLinkCells(sheet, "")
	if err != nil {
		return info, err
	}
	if len(cells) > maxParts {
		return info, errLimit
	}
	for _, area := range cells {
		cell, _, _ := strings.Cut(area, ":")
		ok, target, err := book.GetCellHyperLink(sheet, cell)
		if err != nil {
			return info, err
		}
		if ok {
			info.links[cell] = permittedLink(target)
		}
	}
	return info, nil
}

func (info sheetInfo) display(coord, s string) (string, error) {
	if info.book != nil && s == "" {
		formula, err := info.book.GetCellFormula(info.name, coord)
		if err != nil {
			return "", err
		}
		if formula != "" {
			s = "公式 =" + strings.TrimPrefix(formula, "=")
		}
	}
	if target := info.links[coord]; target != "" && target != s {
		s = strings.TrimSpace(s + " (" + target + ")")
	}
	return s, nil
}
