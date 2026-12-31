package service

import (
	"example.com/wiki/internal/aipquery"
	"go.einride.tech/aip/filtering"
)

var spaceQuery = aipquery.NewQuery(
	[]string{"id", "name", "created_at", "updated_at"},
	filtering.DeclareIdent("id", filtering.TypeString),
	filtering.DeclareIdent("slug", filtering.TypeString),
	filtering.DeclareIdent("name", filtering.TypeString),
	filtering.DeclareIdent("refresh_schedule", filtering.TypeString),
	filtering.DeclareIdent("created_at", filtering.TypeTimestamp),
	filtering.DeclareIdent("updated_at", filtering.TypeTimestamp),
)

var spaceFields = aipquery.Fields{
	Mutable:   []string{"name", "description", "refresh_schedule"},
	Output:    []string{"status", "created_at", "updated_at"},
	Immutable: []string{"slug"},
}

var meta_schemaQuery = aipquery.NewQuery(
	[]string{"id", "title", "created_at", "updated_at"},
	filtering.DeclareIdent("id", filtering.TypeString),
	filtering.DeclareIdent("space_id", filtering.TypeString),
	filtering.DeclareIdent("schema_key", filtering.TypeString),
	filtering.DeclareIdent("title", filtering.TypeString),
	filtering.DeclareIdent("created_at", filtering.TypeTimestamp),
	filtering.DeclareIdent("updated_at", filtering.TypeTimestamp),
)

var meta_schemaFields = aipquery.Fields{
	Mutable:   []string{"title", "properties", "blocks", "kind", "instance_policy", "instance_list", "hint", "backfill", "questions", "ordered_sets", "coverage_review"},
	Output:    []string{},
	Immutable: []string{},
}

var sourceQuery = aipquery.NewQuery(
	[]string{"id", "name", "created_at", "updated_at"},
	filtering.DeclareIdent("id", filtering.TypeString),
	filtering.DeclareIdent("space_id", filtering.TypeString),
	filtering.DeclareIdent("name", filtering.TypeString),
	filtering.DeclareIdent("source_type", filtering.TypeString),
	filtering.DeclareIdent("created_at", filtering.TypeTimestamp),
	filtering.DeclareIdent("updated_at", filtering.TypeTimestamp),
)

var sourceFields = aipquery.Fields{
	Mutable:   []string{"name", "source_type", "tags", "config"},
	Output:    []string{"sync_cursor", "status", "created_at", "updated_at"},
	Immutable: []string{"space_id"},
}

var wiki_pageQuery = aipquery.NewQuery(
	[]string{"id", "title", "created_at", "updated_at"},
	filtering.DeclareIdent("id", filtering.TypeString),
	filtering.DeclareIdent("space_id", filtering.TypeString),
	filtering.DeclareIdent("page_key", filtering.TypeString),
	filtering.DeclareIdent("title", filtering.TypeString),
	filtering.DeclareIdent("created_at", filtering.TypeTimestamp),
	filtering.DeclareIdent("updated_at", filtering.TypeTimestamp),
)

var wiki_pageFields = aipquery.Fields{
	Mutable:   []string{"title", "markdown_body", "source_refs"},
	Output:    []string{"summary", "status", "created_at", "updated_at", "schema_id", "attributes", "entries", "archived", "identity_key", "quality", "comparisons", "attribute_facts", "topic_id"},
	Immutable: []string{"space_id", "page_key"},
}
