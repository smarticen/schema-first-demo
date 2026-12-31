package ingest

import (
	"cmp"
	"image"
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
	if err != nil || !sheetQuery(want) {
		return ""
	}
	loc, err := url.ParseQuery(locator)
	if err != nil || want.Get("sheet") != loc.Get("sheet") || !matchesRow(want, loc) {
		return ""
	}
	area := cmp.Or(want.Get("range"), want.Get("cell"))
	if area == "" {
		return text
	}
	return cellRange(text, area, loc["merge"])
}

func sheetQuery(want url.Values) bool {
	if len(want) == 0 || want.Has("cell") && want.Has("range") {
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

// Excel ranges include the last cell. Rectangle.Max is exclusive.
// A reversed range stays empty (image.Rect would swap its corners).
func parseArea(area string) image.Rectangle {
	left, right, pair := strings.Cut(area, ":")
	if !pair {
		right = left
	}
	x1, y1, e1 := excelize.CellNameToCoordinates(left)
	x2, y2, e2 := excelize.CellNameToCoordinates(right)
	if e1 != nil || e2 != nil {
		return image.Rectangle{}
	}
	return image.Rectangle{Min: image.Pt(x1, y1), Max: image.Pt(x2+1, y2+1)}
}

// A merged region has one actual value at the top-left cell. A query
// intersecting any covered cell returns that coordinate, never invented
// copies of the value at every covered cell.
func cellRange(text, area string, merges []string) string {
	want := parseArea(area)
	if want.Empty() {
		return ""
	}
	owners := map[string]bool{}
	for _, raw := range merges {
		if want.Overlaps(parseArea(raw)) {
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
		if want.Overlaps(parseArea(cell)) || owners[cell] {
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
