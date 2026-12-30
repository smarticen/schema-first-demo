package biz

import (
	"context"
	"database/sql"
	"errors"

	gen "example.com/wiki/internal/biz"
	source "example.com/wiki/internal/biz/contracts/source"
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
	return work.readConnectorItems(ctx, id, gen.QueryConnectorItems)
}
func (work *Workspace) readConnectorItems(ctx context.Context, id string, query gen.Statement) ([]*source.ConnectorItem, error) {
	var items []*source.ConnectorItem
	err := each(ctx, work.store, query, func(row *sql.Rows) error {
		item := &source.ConnectorItem{}
		if err := row.Scan(&item.ExternalId, &item.SourceId, &item.Version, &item.Container, &item.Kind, &item.State); err != nil {
			return err
		}
		items = append(items, item)
		return nil
	}, id)
	return items, err
}
func (work *Workspace) connectorState(ctx context.Context, id string) (*source.DescribeConnectorResponse, error) {
	items, err := work.readConnectorItems(ctx, id, gen.QueryVisibleConnectorItems)
	if err != nil {
		return nil, err
	}
	result := &source.DescribeConnectorResponse{Items: items}
	err = each(ctx, work.store, gen.QueryVisibleConnectorIssues, func(row *sql.Rows) error {
		issue := &source.ConnectorProblem{}
		if err := row.Scan(&issue.ExternalId, &issue.Reason, &issue.Updated); err != nil {
			return err
		}
		issue.Reason = storedProblem(issue.ExternalId, issue.Reason).Message
		result.Issues = append(result.Issues, issue)
		return nil
	}, id)
	return result, err
}

func (work *Workspace) independentSource(ctx context.Context, id string) error {
	var parent string
	err := work.store.One(ctx, gen.QueryConnectorOwner, id).Scan(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return invalid("请在对应的连接器中管理该原件")
}
