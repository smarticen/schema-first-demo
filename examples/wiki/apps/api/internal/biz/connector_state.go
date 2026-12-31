package biz

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"example.com/wiki/internal/domain"
	source "example.com/wiki/internal/domain/contracts/source"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
)

func (work *Workspace) ApplyDescribeConnector(ctx context.Context, req *source.DescribeConnectorRequest, out *source.DescribeConnectorResponse) error {
	root, err := work.sourceForRead(ctx, uuidFrom(req.SourceId))
	if err != nil || root.SpaceId != req.SpaceId || !isRoot(root) {
		return domain.ErrSourceNotFound
	}
	id := root.ID.String()
	out.Items, err = collect(readRows(work.store.Q(ctx).VisibleConnectorItems(ctx, id)), ops.ProjectVisibleConnectorItems)
	if err != nil {
		return err
	}
	out.Issues, err = collect(readRows(work.store.Q(ctx).VisibleConnectorIssues(ctx, id)), func(record queries.VisibleConnectorIssuesRow) (*source.ConnectorProblem, error) {
		issue, err := ops.ProjectVisibleConnectorIssues(record)
		if err != nil {
			return nil, err
		}
		issue.Reason = storedProblem(issue.ExternalId, record.Detail).Message
		return issue, nil
	})
	return err
}
func (work *Workspace) activeConnectorItems(ctx context.Context, id string) ([]*source.ConnectorItem, error) {
	items, err := collect(readRows(work.store.Q(ctx).ConnectorItems(ctx, id)), ops.ProjectConnectorItems)
	return slices.DeleteFunc(items, func(item *source.ConnectorItem) bool { return item.State != "active" }), err
}

func (work *Workspace) independentSource(ctx context.Context, id string) error {
	_, err := work.store.Q(ctx).ConnectorOwner(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return invalid("请在对应的连接器中管理该原件")
}
