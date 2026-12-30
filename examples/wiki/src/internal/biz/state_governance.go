package biz

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
	queries "example.com/wiki/internal/queries"
)

func publishedDefinitions(ctx context.Context, db gen.Statements, space string) (definitions, error) {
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
	e := &evolution{published: current, versions: map[string]int64{}, queued: definitions{}, retired: map[string]retirement{}, pages: map[string][]string{}}
	types, err := work.schemas.ListMetaSchemas(ctx, gen.ListScope("space_id", space), gen.ListLimit(100000))
	if err != nil {
		return nil, err
	}
	for _, item := range types {
		t, err := definition(item)
		if err != nil {
			return nil, err
		}
		e.queued[t.Id] = t
		e.versions[t.Id] = t.Version
	}
	err = readRows(work.store.Q(ctx).Retirements(ctx, space)).each(func(record queries.RetirementsRow) error {
		var id string
		var r retirement
		var version int64
		id, r.strategy, r.target, version = record.SchemaID, record.Strategy, record.TargetID, record.Version
		e.retired[id] = r
		e.versions[id] = version
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = readRows(work.store.Q(ctx).TypeKeys(ctx, space)).each(func(record queries.TypeKeysRow) error {
		e.pages[record.SchemaID] = append(e.pages[record.SchemaID], record.PageKey)
		return nil
	})
	if err != nil {
		return nil, err
	}

	publicationFenceRow, err := work.store.Q(ctx).PublicationFence(ctx, space)
	if err != nil {
		return nil, err
	}
	e.inputs = publicationFenceRow.InputGeneration
	if e.topicTypes, err = work.currentTopicTypes(ctx, space); err != nil {
		return nil, err
	}
	e.ledger, err = loadSchemaHistory(ctx, work.store, space)
	maps.Copy(e.retired, e.ledger.exits)
	return e, err
}

func (work *Workspace) currentTopicTypes(ctx context.Context, space string) (map[string]string, error) {
	types := map[string]string{}
	registry, err := loadTopics(ctx, work.store, space)
	if err != nil {
		return nil, err
	}
	for id, t := range registry {
		if !t.Retired {
			types[id] = t.Schema
		}
	}
	return types, nil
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
	err := readRows(work.store.Q(ctx).Issues(ctx, space)).each(func(record queries.IssuesRow) error {
		var issue meta.GovernanceIssue
		var evidence string
		issue.Kind = record.Kind
		issue.PageKey = record.PageKey
		issue.SourceId = record.SourceID
		issue.SchemaId = record.SchemaID
		issue.Detail = record.Detail
		evidence = record.Evidence
		if err := json.Unmarshal([]byte(evidence), &issue.Evidence); err != nil {
			return err
		}
		out.Issues = append(out.Issues, &issue)
		return nil
	})
	if err != nil {
		return err
	}
	if err = work.collectHealth(ctx, space, published, out); err != nil {
		return err
	}
	out.RecentChanges, err = collect(readRows(work.store.Q(ctx).Changes(ctx, space)), func(record queries.ChangesRow) (*meta.PageChange, error) {
		var c meta.PageChange
		c.RunId = record.RunID
		c.PageKey = record.PageKey
		c.EntryId = record.EntryID
		c.Operation = record.Operation
		c.Reason = record.Reason
		return &c, nil
	})
	return err
}
