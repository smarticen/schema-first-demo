package sftopology

import (
	"fmt"

	"schema-first-demo/internal/sfopts"
)

// Only bounded, public facts. Never include CEL source, patterns or examples.
func fieldConstraints(f sfopts.FieldFacts) []string {
	var limits []string
	add := func(name string, n *uint64) {
		if n != nil {
			limits = append(limits, fmt.Sprintf("%s=%d", name, *n))
		}
	}
	bounds := func(prefix, unit string, b sfopts.Bounds) {
		add(prefix+"."+unit, b.Exact)
		add(prefix+".min_"+unit, b.Min)
		add(prefix+".max_"+unit, b.Max)
	}
	bounds("string", "len", f.StringLength)
	add("string.len_bytes", f.StringBytes.Exact)
	add("string.min_bytes", f.StringBytes.Min)
	add("string.max_bytes", f.StringBytes.Max)
	bounds("bytes", "len", f.BytesLength)
	bounds("repeated", "items", f.Items)
	if f.UniqueItems {
		limits = append(limits, "repeated.unique")
	}
	if len(limits) != 0 && f.IgnoreZero {
		limits = append(limits, "IGNORE_IF_ZERO_VALUE")
	}
	return limits
}
