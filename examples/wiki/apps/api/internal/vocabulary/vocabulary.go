// Package vocabulary compares opaque business labels. Ordered points are
// checked separately by criteria using an explicitly versioned branch.
package vocabulary

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const Literal = "literal"

type Match int

const (
	Excluded Match = iota
	Unknown
	Partial
	Covered
)

func (m Match) String() string {
	return [...]string{"excluded", "unknown", "partial", "covered"}[m]
}

type Domain struct {
	Mode    string
	Catalog string
}

func Valid(mode string) bool { return mode == "" || mode == Literal }

func (d Domain) Check(value string) error {
	switch {
	case !Valid(d.Mode):
		return errors.New("请使用明确的有序集合和区间")
	case strings.TrimSpace(value) == "":
		return errors.New("取值不能为空")
	case d.Catalog == "" || d.Catalog == value && !strings.HasPrefix(d.Catalog, "["):
		return nil
	}
	var options []string
	if json.Unmarshal([]byte(d.Catalog), &options) == nil && slices.Contains(options, value) {
		return nil
	}
	return errors.New("取值不在所属对象的清单内")
}

func (d Domain) Compare(asserted, asked string) Match {
	if d.Check(asserted) != nil || d.Check(asked) != nil {
		return Unknown
	}
	if asserted == asked {
		return Covered
	}
	return Excluded
}
