package biz

import (
	"context"
	"encoding/json"

	metaschemav1 "example.com/wiki/internal/biz/contracts/meta_schema"
)

func (work *Workspace) ComputeSchemaDiff(ctx context.Context, req *metaschemav1.ComputeSchemaDiffRequest) (*metaschemav1.ComputeSchemaDiffResponse, error) {
	stored, err := work.schemas.GetMetaSchema(ctx, uuidFrom(req.Id))
	if err != nil {
		return nil, err
	}
	next, err := definition(stored)
	if err != nil {
		return nil, err
	}
	next.Properties, next.Blocks = req.ProposedProperties, req.ProposedBlocks
	result, err := work.preview(ctx, next.SpaceId, next, retirement{})
	if err != nil {
		return nil, err
	}
	return &metaschemav1.ComputeSchemaDiffResponse{
		Breaking: len(result.BlockedBy) > 0 || result.Strategy == "rebuild",
		Warnings: append(result.BlockedBy, result.Warnings...), ImpactedPageKeys: result.ImpactedPageKeys,
	}, nil
}
func definitionJSON(value any) json.RawMessage {
	if raw, err := json.Marshal(value); err == nil && string(raw) != "null" {
		return raw
	}
	return json.RawMessage("[]")
}
