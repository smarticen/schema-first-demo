package biz

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"slices"

	gen "example.com/wiki/internal/biz"
	meta "example.com/wiki/internal/biz/contracts/meta_schema"
)

// Scan callbacks never issue nested queries. SQLite shares one connection.
func each(ctx context.Context, db gen.Statements, query gen.Statement, read func(*sql.Rows) error, args ...any) error {
	rows, err := db.Many(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err = read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func publishedDefinitions(ctx context.Context, db gen.Statements, space string) (definitions, error) {
	types := definitions{}
	err := each(ctx, db, gen.QueryPublishedDefinitions, func(rows *sql.Rows) error {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		var t blueprint
		if err := json.Unmarshal([]byte(raw), &t); err != nil {
			return err
		}
		canonicalize(&t)
		types[t.Id] = &t
		return nil
	}, space)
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
	err = each(ctx, work.store, gen.QueryRetirements, func(rows *sql.Rows) error {
		var id string
		var r retirement
		var version int64
		if err := rows.Scan(&id, &r.strategy, &r.target, &version); err != nil {
			return err
		}
		e.retired[id] = r
		e.versions[id] = version
		return nil
	}, space)
	if err != nil {
		return nil, err
	}
	err = each(ctx, work.store, gen.QueryTypeKeys, func(rows *sql.Rows) error {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return err
		}
		e.pages[id] = append(e.pages[id], key)
		return nil
	}, space)
	if err != nil {
		return nil, err
	}
	var generation int64
	if err = work.store.One(ctx, gen.QueryPublicationFence, space).Scan(&generation, &e.inputs); err != nil {
		return nil, err
	}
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
	err := work.store.InTx(ctx, func(ctx context.Context) error {
		if err := work.check(ctx, req.SpaceId); err != nil {
			return err
		}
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
	err := each(ctx, work.store, gen.QueryIssues, func(rows *sql.Rows) error {
		var issue meta.GovernanceIssue
		var evidence string
		if err := rows.Scan(&issue.Kind, &issue.PageKey, &issue.SourceId, &issue.SchemaId, &issue.Detail, &evidence); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(evidence), &issue.Evidence); err != nil {
			return err
		}
		out.Issues = append(out.Issues, &issue)
		return nil
	}, space)
	if err != nil {
		return err
	}
	if err = work.collectHealth(ctx, space, published, out); err != nil {
		return err
	}
	return each(ctx, work.store, gen.QueryChanges, func(rows *sql.Rows) error {
		var c meta.PageChange
		if err := rows.Scan(&c.RunId, &c.PageKey, &c.EntryId, &c.Operation, &c.Reason); err != nil {
			return err
		}
		out.RecentChanges = append(out.RecentChanges, &c)
		return nil
	}, space)
}
