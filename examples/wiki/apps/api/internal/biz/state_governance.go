package biz

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"example.com/wiki/internal/aipquery"
	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	ops "example.com/wiki/internal/operations"
	queries "example.com/wiki/internal/queries"
	"github.com/samber/lo"
)

func publishedDefinitions(ctx context.Context, db domain.Statements, space string) (definitions, error) {
	types := definitions{}
	err := readRows(db.Q(ctx).PublishedDefinitions(ctx, space)).each(func(record string) error {
		var t blueprint
		if err := json.Unmarshal([]byte(record), &t); err != nil {
			return err
		}
		canonicalize(&t)
		types[t.Id] = &t
		return nil
	})
	types.inheritMeanings(nil)
	return types, err
}

func (work *Workspace) evolution(ctx context.Context, space string) (*evolution, error) {
	current, err := publishedDefinitions(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	e := &evolution{published: current, versions: map[string]int64{}, queued: definitions{}, retired: map[string]retirement{}}
	types, err := collect(readRows(work.schemas.ListMetaSchemas(ctx, aipquery.ListScope("space_id", space), aipquery.ListLimit(100000))), definition)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		e.queued[t.Id] = t
		e.versions[t.Id] = t.Version
	}
	err = readRows(work.store.Q(ctx).Retirements(ctx, space)).visit(func(record queries.RetirementsRow) {
		e.retired[record.SchemaID] = retirement{record.Strategy, record.TargetID}
		e.versions[record.SchemaID] = record.Version
	})
	if err != nil {
		return nil, err
	}
	rows, err := work.store.Q(ctx).TypeKeys(ctx, space)
	if err != nil {
		return nil, err
	}
	e.pages = lo.GroupByMap(rows, func(row queries.TypeKeysRow) (string, string) { return row.SchemaID, row.PageKey })

	publicationFenceRow, err := work.store.Q(ctx).PublicationFence(ctx, space)
	if err != nil {
		return nil, err
	}
	e.inputs = publicationFenceRow.InputGeneration
	registry, err := loadTopics(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	e.topicTypes = registry.types()
	e.ledger, err = loadSchemaHistory(ctx, work.store, space)
	maps.Copy(e.retired, e.ledger.exits)
	return e, err
}

func (work *Workspace) InspectGovernance(ctx context.Context, req *meta.InspectGovernanceRequest) (*meta.InspectGovernanceResponse, error) {
	out := &meta.InspectGovernanceResponse{}
	err := work.withSpaceGrant(ctx, req.SpaceId, func(ctx context.Context) error {
		current, err := work.evolution(ctx, req.SpaceId)
		if err != nil {
			return err
		}
		for _, id := range slices.Sorted(maps.Keys(current.published)) {
			out.Published = append(out.Published, current.published[id])
		}
		out.Pending = current.plan()
		for _, change := range out.Pending {
			current.impact(change, current.queued)
		}
		return work.readHealth(ctx, req.SpaceId, current.published, out)
	})
	return out, err
}

func (work *Workspace) readHealth(ctx context.Context, space string, published definitions, out *meta.InspectGovernanceResponse) error {
	var err error
	out.Issues, err = collect(readRows(work.store.Q(ctx).Issues(ctx, space)), func(record queries.IssuesRow) (*meta.GovernanceIssue, error) {
		issue, err := ops.ProjectIssues(record)
		if err != nil {
			return nil, err
		}
		return issue, json.Unmarshal([]byte(record.Evidence), &issue.Evidence)
	})
	if err != nil {
		return err
	}
	if err = work.collectHealth(ctx, space, published, out); err != nil {
		return err
	}
	out.RecentChanges, err = collect(readRows(work.store.Q(ctx).Changes(ctx, space)), ops.ProjectChanges)
	return err
}
