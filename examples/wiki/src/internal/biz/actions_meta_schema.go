package biz

import (
	"context"
	"encoding/json"

	metaschemav1 "example.com/wiki/internal/biz/contracts/meta_schema"
)

func (work *Workspace) ComputeSchemaDiff(ctx context.Context, req *metaschemav1.ComputeSchemaDiffRequest) (*metaschemav1.ComputeSchemaDiffResponse, error) {
	changes, keys, err := work.Diff(ctx, req.Id, definitionJSON(req.ProposedProperties), definitionJSON(req.ProposedBlocks))
	return &metaschemav1.ComputeSchemaDiffResponse{Breaking: len(changes) > 0, Warnings: changes, ImpactedPageKeys: keys}, err
}

func definitionJSON(value any) json.RawMessage {
	if raw, err := json.Marshal(value); err == nil && string(raw) != "null" {
		return raw
	}
	return json.RawMessage("[]")
}
