package aipquery

import (
	"go.einride.tech/aip/filtering"
	"go.einride.tech/aip/ordering"
)

// ListOption configures resource list queries.
type ListOption func(*ListOptions)

// ListOptions holds shared AIP list query options.
type ListOptions struct {
	Filter     filtering.Filter
	OrderBy    ordering.OrderBy
	Offset     int
	Limit      int
	ScopeField string
	ScopeValue string
}

// ListFilter sets a standard AIP filter.
func ListFilter(filter filtering.Filter) ListOption {
	return func(o *ListOptions) {
		o.Filter = filter
	}
}

// ListOrderBy sets a standard AIP order_by value.
func ListOrderBy(orderBy ordering.OrderBy) ListOption {
	return func(o *ListOptions) {
		o.OrderBy = orderBy
	}
}

// ListOffset sets an offset.
func ListOffset(offset int) ListOption {
	return func(o *ListOptions) {
		o.Offset = offset
	}
}

// ListLimit sets a limit.
func ListLimit(limit int) ListOption {
	return func(o *ListOptions) {
		o.Limit = limit
	}
}

// ListScope constrains a list query to a single scope/tenant value.
func ListScope(field, value string) ListOption {
	return func(o *ListOptions) {
		o.ScopeField = field
		o.ScopeValue = value
	}
}
