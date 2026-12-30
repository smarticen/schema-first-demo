package ingest

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Locate recognizes parser-produced positions. A sheet range is evaluated
// in that sheet only. A missing cell never falls back to the whole page.
func Locate(text, locator, query string) string {
	query = strings.TrimPrefix(query, "#")
	if locator == query && query != "" {
		return text
	}
	if !strings.Contains(locator, "range=") {
		return ""
	}
	want, err := url.ParseQuery(query)
	if err != nil || len(want) == 0 {
		return ""
	}
	loc, err := url.ParseQuery(locator)
	if err != nil || want.Get("sheet") != loc.Get("sheet") {
		return ""
	}
	if !validLocator(want, loc) {
		return ""
	}
	return locateSheetRow(text, want, loc)
}

func locateSheetRow(text string, want, loc url.Values) string {
	area := want.Get("range")
	if area == "" {
		area = want.Get("cell")
	}
	if area == "" && (want.Get("sheet") != "" || want.Get("row") != "") {
		return text
	}
	return cellRange(text, area, loc["merge"])
}
func validLocator(want, loc url.Values) bool {
	if !matchesRow(want, loc) {
		return false
	}
	if want.Has("cell") && want.Has("range") {
		return false
	}
	for key, values := range want {
		switch key {
		case "sheet", "range", "row", "cell":
		default:
			return false
		}
		if len(values) != 1 || values[0] == "" {
			return false
		}
	}
	return true
}

type cellArea struct{ x1, y1, x2, y2 int }

func parseArea(area string) (cellArea, bool) {
	left, right, pair := strings.Cut(area, ":")
	if !pair {
		right = left
	}
	x1, y1, err := excelize.CellNameToCoordinates(left)
	if err != nil {
		return cellArea{}, false
	}
	x2, y2, err := excelize.CellNameToCoordinates(right)
	if err != nil || x1 > x2 || y1 > y2 {
		return cellArea{}, false
	}
	return cellArea{x1, y1, x2, y2}, true
}

func (a cellArea) overlaps(b cellArea) bool {
	return a.x1 <= b.x2 && a.x2 >= b.x1 && a.y1 <= b.y2 && a.y2 >= b.y1
}

// A merged region has one actual value at the top-left cell. A query
// intersecting any covered cell returns that coordinate, never invented
// copies of the value at every covered cell.
func cellRange(text, area string, merges []string) string {
	want, ok := parseArea(area)
	if !ok {
		return ""
	}
	owners := map[string]bool{}
	for _, raw := range merges {
		if box, valid := parseArea(raw); valid && want.overlaps(box) {
			top, _, _ := strings.Cut(raw, ":")
			owners[top] = true
		}
	}
	var keep []string
	for v := range strings.SplitSeq(text, "\t") {
		cell, val, ok := strings.Cut(v, "=")
		if !ok || (len(merges) > 0 && val == "") {
			continue
		}
		one, valid := parseArea(cell)
		if valid && (want.overlaps(one) || owners[cell]) {
			keep = append(keep, v)
		}
	}
	return strings.Join(keep, "\t")
}
func matchesRow(want, loc url.Values) bool {
	if row := want.Get("row"); row != "" && row != loc.Get("row") {
		// XLSX row locators carry the exact range, while CSV uses row=N.
		first, _, _ := strings.Cut(loc.Get("range"), ":")
		_, y, err := excelize.CellNameToCoordinates(first)
		if loc.Get("row") != "" || err != nil || row != strconv.Itoa(y) {
			return false
		}
	}
	return true
}
