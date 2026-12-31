package biz

import (
	"context"

	wikipagev1 "example.com/wiki/internal/domain/contracts/wiki_page"
)

func (work *Workspace) GetPageGraph(ctx context.Context, req *wikipagev1.GetPageGraphRequest) (*wikipagev1.GetPageGraphResponse, error) {
	key, edges, err := work.Graph(ctx, req.Id)
	reply := &wikipagev1.GetPageGraphResponse{PageKey: key}
	for _, edge := range edges {
		reply.Edges = append(reply.Edges, &wikipagev1.PageEdge{FromPageKey: edge.From, ToPageKey: edge.To, Relation: edge.Kind})
	}
	return reply, err
}
