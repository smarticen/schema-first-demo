package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/wiki/internal/domain"
	meta "example.com/wiki/internal/domain/contracts/meta_schema"
	retrieve "example.com/wiki/internal/domain/contracts/retrieval"
	wiki "example.com/wiki/internal/domain/contracts/wiki_page"
	queries "example.com/wiki/internal/queries"
	"example.com/wiki/internal/biz"
)

// BenchmarkWikiRetrieval measures the business calls, excluding setup, wire
// serialization and embedding latency. Each scale has a private
// database with real migrations, lexical search and change triggers.
// go test -p 1 ./tests/integration -run '^$' -bench '^BenchmarkWikiRetrieval$' -benchtime=1x -benchmem -cpu 1
func BenchmarkWikiRetrieval(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			app := scaleFixture(b, n)
			app.directory(b)
			app.retrieval(b)
			app.preview(b)
			app.cursorAfterEmbedding(b)
		})
	}
}

type measuredStatements struct {
	domain.Statements
	db      *sql.DB
	reads   atomic.Int64
	queries queries.Querier
}

type measuredReader struct {
	queries.DBTX
	reads *atomic.Int64
}

func (s *measuredStatements) bind(reader queries.DBTX) queries.Querier {
	counted := measuredReader{reader, &s.reads}
	if s.Dialect() == "postgres" {
		return queries.NewPostgres(counted)
	}
	return queries.New(counted)
}

type measuredTxKey struct{}

// Install the counter on both the fixture pool and transaction. Only the
// benchmark's bound statements use this adapter, keeping CRUD reads separate.
func (s *measuredStatements) InTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(measuredTxKey{}) != nil {
		return fn(ctx)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.bind(tx)
	if err := fn(context.WithValue(ctx, measuredTxKey{}, q)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *measuredStatements) Q(ctx context.Context) queries.Querier {
	if q, ok := ctx.Value(measuredTxKey{}).(queries.Querier); ok {
		return q
	}
	return s.queries
}
func (r measuredReader) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	r.reads.Add(1)
	return r.DBTX.QueryRowContext(ctx, query, args...)
}
func (r measuredReader) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.reads.Add(1)
	return r.DBTX.QueryContext(ctx, query, args...)
}

type scaleApp struct {
	*fixture
	meter *measuredStatements
	count int32
	space string
	work  *biz.Workspace
}

func (s scaleApp) run(b *testing.B, name string, op func(*testing.B)) {
	b.Run(name, func(b *testing.B) {
		s.meter.reads.Store(0)
		b.ReportAllocs()
		for b.Loop() {
			op(b)
		}
		// Counts calls through bound statements, excluding generated CRUD.
		b.ReportMetric(float64(s.meter.reads.Load())/float64(b.N), "bound-reads/op")
	})
}

func (s scaleApp) directory(b *testing.B) {
	top := &wiki.BrowseDirectoryRequest{SpaceId: s.space, IncludeRecent: true}
	s.run(b, "Groups", func(b *testing.B) {
		got, err := s.work.BrowseDirectory(b.Context(), top)
		if err != nil || got.Total != s.count || len(got.Groups) != 1 || len(got.Groups[0].Recent) != 20 {
			b.Fatal("group listing", err)
		}
	})
	query := wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: "bench", Limit: 50}
	first, err := s.work.BrowseDirectory(b.Context(), &query)
	if err != nil || first.Total != s.count || len(first.Items) != 50 || first.NextCursor == "" {
		b.Fatal("missing first page or cursor", err)
	}
	for _, mode := range []string{"First", "Next", "Filtered"} {
		req := query
		switch mode {
		case "Next":
			req.Cursor = first.NextCursor
		case "Filtered":
			req.Filters = map[string]string{"team": "ops"}
		}
		s.run(b, mode, func(b *testing.B) {
			got, err := s.work.BrowseDirectory(b.Context(), &req)
			if err != nil || got.Total != s.count || len(got.Items) != 50 || got.NextCursor == "" {
				b.Fatal("incomplete page", err)
			}
			if (mode == "Next") == (first.Items[0].Id == got.Items[0].Id) {
				b.Fatal("inconsistent page boundary")
			}
		})
	}
}

func (s scaleApp) retrieval(b *testing.B) {
	for _, probe := range []struct {
		name, query string
		hits        int
	}{
		{"Miss", "absenttoken", 0}, {"Selective", "lookupitem00002", 1},
		{"Identifier", "ERR_DEMO_item00002", 2}, {"Broad", "common", 10},
	} {
		s.run(b, probe.name, func(b *testing.B) {
			got, err := s.work.SearchKnowledge(b.Context(), &retrieve.SearchKnowledgeRequest{SpaceId: s.space, Query: probe.query, TopK: 10})
			if err != nil {
				b.Fatal(err)
			}
			if len(got.RawHits)+len(got.WikiHits) != probe.hits {
				b.Fatalf("%s got %d raw and %d wiki hits, want %d total", probe.query, len(got.RawHits), len(got.WikiHits), probe.hits)
			}
			if probe.hits > 0 && (len(got.WikiHits) == 0 || !strings.Contains(got.WikiHits[0].Snippet, probe.query)) {
				b.Fatal("wrong source selected")
			}
		})
	}
}

func (s scaleApp) preview(b *testing.B) {
	status, err := s.work.InspectGovernance(b.Context(), &meta.InspectGovernanceRequest{SpaceId: s.space})
	if err != nil || len(status.Published) != 1 {
		b.Fatal("missing schema", err)
	}
	change := *status.Published[0]
	change.Title = "新标题"
	s.run(b, "Preview", func(b *testing.B) {
		copy := change
		got, err := s.work.PreviewEvolution(b.Context(), &meta.PreviewEvolutionRequest{SpaceId: s.space, Proposed: &copy})
		if err != nil || got.PageCount != s.count || len(got.BlockedBy) > 0 {
			b.Fatal("wrong impact", err)
		}
	})
}

// A model cache fill changes no directory data. Measure false cursor
// invalidation separately from the cost of page traversal.
func (s scaleApp) cursorAfterEmbedding(b *testing.B) {
	b.Run("AfterEmbedding", func(b *testing.B) {
		req := wiki.BrowseDirectoryRequest{SpaceId: s.space, NodeType: "bench", Limit: 50}
		first, err := s.work.BrowseDirectory(b.Context(), &req)
		if err != nil || first.NextCursor == "" {
			b.Fatal("missing cursor", err)
		}
		req.Cursor = first.NextCursor
		_, err = s.db.ExecContext(b.Context(), `INSERT INTO search_embeddings(chunk_id,model,embedding)
            SELECT id,'bench',? FROM search_chunks ORDER BY id LIMIT 1
            ON CONFLICT(chunk_id,model) DO UPDATE SET embedding=excluded.embedding`, []byte{0, 0, 128, 63})
		if err != nil {
			b.Fatal(err)
		}
		restarts := 0
		for b.Loop() {
			got, err := s.work.BrowseDirectory(b.Context(), &req)
			if err != nil && strings.Contains(err.Error(), "第一页") {
				restarts++
				continue
			}
			if err != nil || got.Total != s.count || len(got.Items) != 50 || first.Items[0].Id == got.Items[0].Id {
				b.Fatal("unexpected cursor result", err)
			}
		}
		b.ReportMetric(float64(restarts)/float64(b.N), "restarts/op")
	})
}

func scaleFixture(b *testing.B, n int) scaleApp {
	b.Helper()
	for _, name := range []string{"WIKI_EMBED_URL", "WIKI_EMBED_MODEL"} {
		b.Setenv(name, "")
	}
	f := newPublisher(b)
	ctx := b.Context()
	space, err := f.deps.Space.CreateSpace(ctx, &domain.Space{Name: "Scale", Slug: "scale"})
	if err != nil {
		b.Fatal(err)
	}
	id := space.ID.String()
	kind, err := f.createMetaSchema(ctx, &domain.MetaSchema{
		SpaceId: id, SchemaKey: "bench", Title: "指南", Properties: json.RawMessage(`[{"key":"team","value_type":"text"}]`),
	})
	if err != nil {
		b.Fatal(err)
	}
	_, err = f.deps.Source.CreateSource(ctx, &domain.Source{SpaceId: id, Name: "seeditem", SourceType: "markdown",
		Config: map[string]string{"schema_id": kind.ID.String(), "team": "ops", "content": "common lookupseeditem ERR_DEMO_seeditem"}})
	if err != nil {
		b.Fatal(err)
	}
	run, err := f.work.Refresh(ctx, id, false, nil)
	if err != nil || run.State != "succeeded" {
		b.Fatal(run, err)
	}
	// The first page is really compiled. Expand that exact shape with
	// separate source, topic, page and citation identities in one transaction.
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, f.db.bind(scaleRows, 1), n); err != nil {
		b.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, scaleClone); err != nil {
		b.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	var pages, chunks, terms, anchors int
	err = f.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM wiki_pages),(SELECT count(*) FROM search_chunks),
      (SELECT count(*) FROM search_lex),(SELECT count(*) FROM entry_evidence)`).Scan(&pages, &chunks, &terms, &anchors)
	if err != nil || pages != n || chunks != 2*n || terms != chunks || anchors != n {
		b.Fatalf("bad scale fixture pages=%d chunks=%d terms=%d anchors=%d err=%v", pages, chunks, terms, anchors, err)
	}
	d := f.deps
	meter := &measuredStatements{Statements: d.Statements, db: f.db.DB}
	meter.queries = meter.bind(f.db.DB)
	d.Statements = meter
	return scaleApp{f, meter, int32(n), id, biz.Build(d).(*biz.Workspace)}
}

const scaleRows = `CREATE TEMP TABLE copies AS
WITH RECURSIVE seq(i) AS (VALUES(2) UNION ALL SELECT i+1 FROM seq WHERE i<?)
SELECT 'item'||substr('00000'||i,length('00000'||i)-4) term,'10000000-0000-4000-8000-'||substr('000000000000'||i,length('000000000000'||i)-11) src,
  '20000000-0000-4000-8000-'||substr('000000000000'||i,length('000000000000'||i)-11) page,'30000000-0000-4000-8000-'||substr('000000000000'||i,length('000000000000'||i)-11) topic,
  p.source_id original,p.page_id seed,w.page_key original_key,replace(w.page_key,'seeditem','item'||substr('00000'||i,length('00000'||i)-4)) route
FROM seq CROSS JOIN publications p JOIN wiki_pages w ON w.id=p.page_id`

const scaleClone = `
CREATE TEMP TABLE fragments AS SELECT c.*,l.title,l.fragment FROM search_chunks c JOIN search_lex l ON l.rowid=c.id;
INSERT INTO sources(id,space_id,name,source_type,config,sync_cursor,created_at,updated_at)
SELECT m.src,s.space_id,m.term,s.source_type,replace(s.config,'seeditem',m.term),s.sync_cursor,s.created_at,s.updated_at
FROM copies m JOIN sources s ON s.id=m.original;
INSERT INTO source_versions(source_id,cursor,content,origin,asset)
SELECT m.src,v.cursor,replace(v.content,'seeditem',m.term),v.origin,v.asset
FROM copies m JOIN source_versions v ON v.source_id=m.original;
INSERT INTO source_metadata(source_id,cursor,name,source_type,attributes)
SELECT m.src,d.cursor,m.term,d.source_type,d.attributes FROM copies m JOIN source_metadata d ON d.source_id=m.original;
INSERT INTO wiki_pages(id,space_id,page_key,title,summary,markdown_body,version,source_refs,created_at,updated_at,
  schema_id,attributes,entries,identity_key,quality,topic_id)
SELECT m.page,w.space_id,m.route,m.term,replace(w.summary,'seeditem',m.term),replace(w.markdown_body,'seeditem',m.term),
  w.version,replace(w.source_refs,m.original,m.src),w.created_at,w.updated_at,w.schema_id,w.attributes,
  replace(replace(w.entries,'seeditem',m.term),m.original,m.src),m.term,w.quality,m.topic
FROM copies m JOIN wiki_pages w ON w.id=m.seed;
INSERT INTO topic_registry(space_id,topic_id,schema_id,identity_key,page_key)
SELECT w.space_id,m.topic,w.schema_id,m.term,m.route FROM copies m JOIN wiki_pages w ON w.id=m.seed;
INSERT INTO publications(source_id,page_id,cursor,page_version,schema_id,schema_version)
SELECT m.src,m.page,p.cursor,p.page_version,p.schema_id,p.schema_version FROM copies m JOIN publications p ON p.source_id=m.original;
INSERT INTO entry_evidence(space_id,page_key,entry_id,source_id,cursor,anchor)
SELECT e.space_id,m.route,e.entry_id,m.src,e.cursor,e.anchor FROM copies m JOIN entry_evidence e ON e.source_id=m.original;
INSERT INTO search_chunks(space_id,channel,subject,item,cursor,payload)
SELECT f.space_id,f.channel,CASE f.channel WHEN 'wiki' THEN m.route ELSE m.src END,f.item,f.cursor,
  replace(replace(f.payload,'seeditem',m.term),m.original,m.src) FROM copies m CROSS JOIN fragments f;
INSERT INTO search_lex(rowid,title,fragment)
SELECT c.id,replace(f.title,'seeditem',m.term),replace(f.fragment,'seeditem',m.term)
FROM copies m CROSS JOIN fragments f JOIN search_chunks c ON c.space_id=f.space_id AND c.channel=f.channel
  AND c.subject=CASE f.channel WHEN 'wiki' THEN m.route ELSE m.src END AND c.item=f.item;`
