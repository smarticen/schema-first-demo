package server

import (
	"encoding/json"
	stdhttp "net/http"

	"github.com/go-kratos/kratos/v3/transport/http"
)

// MCPToolSpec describes an application tool exposed by the Wiki MCP endpoint.
type MCPToolSpec struct {
	Name        string   `json:"name"`
	Service     string   `json:"service"`
	Method      string   `json:"method"`
	HTTPMethod  string   `json:"http_method"`
	HTTPPath    string   `json:"http_path"`
	Description string   `json:"description"`
	InputFields []string `json:"input_fields"`
}

// MCPTools returns the catalog of application tools declared in Protobuf meta options.
func MCPTools() []MCPToolSpec {
	return []MCPToolSpec{
		{
			Name:        "wiki_read_page",
			Service:     "wiki.v1.WikiService",
			Method:      "ReadPublishedPage",
			HTTPMethod:  "GET",
			HTTPPath:    "/v1/spaces/{space_id}/page",
			Description: "Read a stable key, following validated in-space redirects.",
			InputFields: []string{"space_id", "page_key"},
		},
		{
			Name:        "wiki_list_pages",
			Service:     "wiki.v1.WikiService",
			Method:      "BrowseDirectory",
			HTTPMethod:  "GET",
			HTTPPath:    "/v1/spaces/{space_id}/directory",
			Description: "Count types or browse a bounded page of titles and facets.",
			InputFields: []string{"space_id", "node_type", "filters", "cursor", "limit", "query", "linked_to", "archived", "include_recent", "page_keys", "linked_from", "group_links"},
		},
		{
			Name:        "wiki_search",
			Service:     "retrieval.v1.RetrievalService",
			Method:      "SearchKnowledge",
			HTTPMethod:  "POST",
			HTTPPath:    "/v1/retrieval/search",
			Description: "SearchKnowledge combines full-text and multimodal search within explicitly declared applicability conditions.",
			InputFields: []string{"space_id", "query", "image_asset_id", "top_k", "image_data", "node_type", "source_type", "source_id", "filters", "subject", "conditions", "fact", "evidence_budget"},
		},
		{
			Name:        "raw_read_source",
			Service:     "retrieval.v1.RetrievalService",
			Method:      "ReadRawSource",
			HTTPMethod:  "GET",
			HTTPPath:    "/v1/retrieval/sources/{source_id}",
			Description: "ReadRawSource fetches original source text or anchored snippets by version.",
			InputFields: []string{"space_id", "source_id", "version", "anchor"},
		},
		{
			Name:        "raw_get_file",
			Service:     "retrieval.v1.RetrievalService",
			Method:      "GetRawFile",
			HTTPMethod:  "GET",
			HTTPPath:    "/v1/retrieval/files/{file_id}",
			Description: "GetRawFile returns authorized file metadata and download URL for a specific source version.",
			InputFields: []string{"space_id", "file_id", "version"},
		},
		{
			Name:        "raw_get_asset",
			Service:     "retrieval.v1.RetrievalService",
			Method:      "GetRawAsset",
			HTTPMethod:  "GET",
			HTTPPath:    "/v1/retrieval/assets/{asset_id}",
			Description: "GetRawAsset returns metadata and an access-controlled URL for images, GIFs, and other media assets.",
			InputFields: []string{"space_id", "asset_id", "version"},
		},
	}
}

// RegisterMCPHTTPEndpoint mounts the generated tool catalog on the Kratos HTTP server.
func RegisterMCPHTTPEndpoint(srv *http.Server) {
	srv.HandleFunc("/mcp/tools", func(w stdhttp.ResponseWriter, _ *stdhttp.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(MCPTools())
	})
}
