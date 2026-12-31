package mcpclient

import (
	"context"
	"encoding/json"
	"errors"

	"connectrpc.com/connect"
	pb_embeddingindexv1 "example.com/wiki/api/retrieval/v1"
	pb_wikipagev1 "example.com/wiki/api/wiki/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var (
	ErrArguments = errors.New("invalid tool arguments")
	ErrScope     = errors.New("scope is bound by the caller")
)

type ReadTool struct {
	Name, Method, Description, Permission, ScopeField string
	InputSchema                                       json.RawMessage
	Call                                              func(context.Context, json.RawMessage) (json.RawMessage, error)
}

// ReadTools binds a trusted Connect base URL, scope and authorization header.
// The application owns endpoint validation, credentials and MCP registration.
func ReadTools(http connect.HTTPClient, baseURL, scope, authorization string) ([]ReadTool, error) {
	if scope == "" || authorization == "" {
		return nil, ErrScope
	}
	return []ReadTool{
		{
			Name: "wiki_read_page", Method: "ReadPublishedPage", Description: "Read a stable key, following validated in-space redirects.",
			Permission: "wiki:read", ScopeField: "space_id",
			InputSchema: json.RawMessage("{\"additionalProperties\":false,\"properties\":{\"page_key\":{\"type\":\"string\"}},\"type\":\"object\"}"),
			Call: unary(connect.NewClient[pb_wikipagev1.ReadPublishedPageRequest, pb_wikipagev1.WikiPage](http, baseURL+"/wiki.v1.WikiService/ReadPublishedPage"),
				authorization, "space_id", "spaceId",
				func(in *pb_wikipagev1.ReadPublishedPageRequest) { in.SpaceId = scope }),
		},
		{
			Name: "wiki_list_pages", Method: "BrowseDirectory", Description: "Count types or browse a bounded page of titles and facets.",
			Permission: "wiki:read", ScopeField: "space_id",
			InputSchema: json.RawMessage("{\"additionalProperties\":false,\"properties\":{\"archived\":{\"type\":\"boolean\"},\"cursor\":{\"type\":\"string\"},\"filters\":{\"additionalProperties\":{\"type\":\"string\"},\"type\":\"object\"},\"group_links\":{\"type\":\"boolean\"},\"include_recent\":{\"type\":\"boolean\"},\"limit\":{\"type\":\"integer\"},\"linked_from\":{\"type\":\"string\"},\"linked_to\":{\"type\":\"string\"},\"node_type\":{\"type\":\"string\"},\"page_keys\":{\"items\":{\"type\":\"string\"},\"maxItems\":100,\"type\":\"array\"},\"query\":{\"type\":\"string\"}},\"type\":\"object\"}"),
			Call: unary(connect.NewClient[pb_wikipagev1.BrowseDirectoryRequest, pb_wikipagev1.BrowseDirectoryResponse](http, baseURL+"/wiki.v1.WikiService/BrowseDirectory"),
				authorization, "space_id", "spaceId",
				func(in *pb_wikipagev1.BrowseDirectoryRequest) { in.SpaceId = scope }),
		},
		{
			Name: "wiki_search", Method: "SearchKnowledge", Description: "SearchKnowledge combines full-text and multimodal search within explicitly declared applicability conditions.",
			Permission: "retrieval:read", ScopeField: "space_id",
			InputSchema: json.RawMessage("{\"additionalProperties\":false,\"properties\":{\"conditions\":{\"additionalProperties\":{\"type\":\"string\"},\"type\":\"object\"},\"evidence_budget\":{\"type\":\"integer\"},\"fact\":{\"additionalProperties\":false,\"properties\":{\"axes\":{\"items\":{\"additionalProperties\":false,\"properties\":{\"id\":{\"minLength\":1,\"type\":\"string\"},\"value\":{\"minLength\":1,\"type\":\"string\"}},\"type\":\"object\"},\"type\":\"array\"},\"owner_id\":{\"type\":\"string\"},\"primary\":{\"additionalProperties\":false,\"properties\":{\"branch_id\":{\"type\":\"string\"},\"kind\":{\"type\":\"string\"},\"member_id\":{\"type\":\"string\"},\"revision\":{\"type\":\"integer\"},\"set_id\":{\"type\":\"string\"},\"text\":{\"type\":\"string\"}},\"type\":\"object\"},\"question_id\":{\"type\":\"string\"},\"topic_id\":{\"type\":\"string\"}},\"type\":\"object\"},\"filters\":{\"additionalProperties\":{\"type\":\"string\"},\"type\":\"object\"},\"image_asset_id\":{\"type\":\"string\"},\"image_data\":{\"type\":\"string\"},\"node_type\":{\"type\":\"string\"},\"query\":{\"type\":\"string\"},\"source_id\":{\"type\":\"string\"},\"source_type\":{\"type\":\"string\"},\"subject\":{\"type\":\"string\"},\"top_k\":{\"type\":\"integer\"}},\"type\":\"object\"}"),
			Call: unary(connect.NewClient[pb_embeddingindexv1.SearchKnowledgeRequest, pb_embeddingindexv1.SearchKnowledgeResponse](http, baseURL+"/retrieval.v1.RetrievalService/SearchKnowledge"),
				authorization, "space_id", "spaceId",
				func(in *pb_embeddingindexv1.SearchKnowledgeRequest) { in.SpaceId = scope }),
		},
		{
			Name: "raw_read_source", Method: "ReadRawSource", Description: "ReadRawSource fetches original source text or anchored snippets by version.",
			Permission: "retrieval:read", ScopeField: "space_id",
			InputSchema: json.RawMessage("{\"additionalProperties\":false,\"properties\":{\"anchor\":{\"type\":\"string\"},\"source_id\":{\"type\":\"string\"},\"version\":{\"type\":\"string\"}},\"type\":\"object\"}"),
			Call: unary(connect.NewClient[pb_embeddingindexv1.ReadRawSourceRequest, pb_embeddingindexv1.ReadRawSourceResponse](http, baseURL+"/retrieval.v1.RetrievalService/ReadRawSource"),
				authorization, "space_id", "spaceId",
				func(in *pb_embeddingindexv1.ReadRawSourceRequest) { in.SpaceId = scope }),
		},
		{
			Name: "raw_get_file", Method: "GetRawFile", Description: "GetRawFile returns authorized file metadata and download URL for a specific source version.",
			Permission: "retrieval:read", ScopeField: "space_id",
			InputSchema: json.RawMessage("{\"additionalProperties\":false,\"properties\":{\"file_id\":{\"type\":\"string\"},\"version\":{\"type\":\"string\"}},\"type\":\"object\"}"),
			Call: unary(connect.NewClient[pb_embeddingindexv1.GetRawFileRequest, pb_embeddingindexv1.GetRawFileResponse](http, baseURL+"/retrieval.v1.RetrievalService/GetRawFile"),
				authorization, "space_id", "spaceId",
				func(in *pb_embeddingindexv1.GetRawFileRequest) { in.SpaceId = scope }),
		},
		{
			Name: "raw_get_asset", Method: "GetRawAsset", Description: "GetRawAsset returns metadata and an access-controlled URL for images, GIFs, and other media assets.",
			Permission: "retrieval:read", ScopeField: "space_id",
			InputSchema: json.RawMessage("{\"additionalProperties\":false,\"properties\":{\"asset_id\":{\"type\":\"string\"},\"version\":{\"type\":\"string\"}},\"type\":\"object\"}"),
			Call: unary(connect.NewClient[pb_embeddingindexv1.GetRawAssetRequest, pb_embeddingindexv1.GetRawAssetResponse](http, baseURL+"/retrieval.v1.RetrievalService/GetRawAsset"),
				authorization, "space_id", "spaceId",
				func(in *pb_embeddingindexv1.GetRawAssetRequest) { in.SpaceId = scope }),
		},
	}, nil
}

// Inspect key presence before ProtoJSON collapses null and default values.
// ProtoJSON remains responsible for decoding names, values and unknown fields.
func unary[I, O any, In interface {
	*I
	proto.Message
}, Out interface {
	*O
	proto.Message
}](client *connect.Client[I, O], authorization, key, alias string, bind func(*I)) func(context.Context, json.RawMessage) (json.RawMessage, error) {
	return func(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
		in := new(I)
		if len(args) > 0 {
			var fields map[string]json.RawMessage
			if json.Unmarshal(args, &fields) != nil || fields == nil {
				return nil, ErrArguments
			}
			if fields[key] != nil || fields[alias] != nil {
				return nil, ErrScope
			}
			if protojson.Unmarshal(args, In(in)) != nil {
				return nil, ErrArguments
			}
		}
		bind(in)
		req := connect.NewRequest(in)
		req.Header().Set("Authorization", authorization)
		res, err := client.CallUnary(ctx, req)
		if err != nil {
			return nil, err
		}
		return (protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true}).Marshal(Out(res.Msg))
	}
}
