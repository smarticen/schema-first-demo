package biz

import (
	"context"
	"database/sql"
	"errors"

	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
	queries "example.com/wiki/internal/queries"
)

func (work *Workspace) DescribeConnector(ctx context.Context, req *source.DescribeConnectorRequest) (*source.DescribeConnectorResponse, error) {
	var result *source.DescribeConnectorResponse
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		root, err := work.sourceForRead(ctx, uuidFrom(req.SourceId))
		if err != nil || root.SpaceId != req.SpaceId || !isRoot(root) {
			return gen.ErrSourceNotFound
		}
		result, err = work.connectorState(ctx, root.ID.String())
		return err
	})
	return result, err
}
func (work *Workspace) connectorItems(ctx context.Context, id string) ([]*source.ConnectorItem, error) {
	return collect(readRows(work.store.Q(ctx).ConnectorItems(ctx, id)), connectorItem)
}
func connectorItem(row queries.ConnectorItemsRow) (*source.ConnectorItem, error) {
	return &source.ConnectorItem{ExternalId: row.ExternalID, SourceId: row.SourceID, Version: row.RemoteCursor, Container: row.Container, Kind: row.Kind, State: row.State}, nil
}
func (work *Workspace) connectorState(ctx context.Context, id string) (*source.DescribeConnectorResponse, error) {
	items, err := collect(readRows(work.store.Q(ctx).VisibleConnectorItems(ctx, id)), func(row queries.VisibleConnectorItemsRow) (*source.ConnectorItem, error) {
		return connectorItem(queries.ConnectorItemsRow(row))
	})
	if err != nil {
		return nil, err
	}
	issues, err := collect(readRows(work.store.Q(ctx).VisibleConnectorIssues(ctx, id)), func(record queries.VisibleConnectorIssuesRow) (*source.ConnectorProblem, error) {
		issue := &source.ConnectorProblem{}
		issue.ExternalId, issue.Reason, issue.Updated = record.ExternalID, record.Detail, record.UpdatedAt
		issue.Reason = storedProblem(issue.ExternalId, issue.Reason).Message
		return issue, nil
	})
	return &source.DescribeConnectorResponse{Items: items, Issues: issues}, err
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
