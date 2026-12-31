package service

import (
	"example.com/todo/internal/aipquery"
	"go.einride.tech/aip/filtering"
)

var todoQuery = aipquery.NewQuery(
	[]string{"id", "title", "created_at", "updated_at"},
	filtering.DeclareIdent("id", filtering.TypeString),
	filtering.DeclareIdent("title", filtering.TypeString),
	filtering.DeclareIdent("content", filtering.TypeString),
	filtering.DeclareIdent("completed", filtering.TypeBool),
	filtering.DeclareIdent("created_at", filtering.TypeTimestamp),
	filtering.DeclareIdent("updated_at", filtering.TypeTimestamp),
)

var todoFields = aipquery.Fields{
	Mutable:   []string{"title", "content", "completed"},
	Output:    []string{"created_at", "updated_at", "status"},
	Immutable: []string{},
}
