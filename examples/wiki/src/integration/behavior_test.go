package integration

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	auditv1 "example.com/wiki/api/audit/v1"
	compilerv1 "example.com/wiki/api/compiler/v1"
	schema "example.com/wiki/api/metaschema/v1"
	refresh "example.com/wiki/api/refresh/v1"
	retrieval "example.com/wiki/api/retrieval/v1"
	arch "example.com/wiki/api/sf/arch/v2"
	source "example.com/wiki/api/source/v1"
	space "example.com/wiki/api/space/v1"
	wiki "example.com/wiki/api/wiki/v1"
	"example.com/wiki/app/internal/biz"
	"example.com/wiki/internal/service"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type businessStep struct {
	source, event, target string
}

type businessTrace struct {
	steps []businessStep
	state string
}

func (r *businessTrace) observe(event, target string) {
	r.steps = append(r.steps, businessStep{r.state, event, target})
	r.state = target
}

// Compare the declared state machine with independently observed writes and
// responses. Each scenario starts fresh, while coverage spans all scenarios.
func checkBehavior(t *testing.T, svc protoreflect.ServiceDescriptor, terminal []string, runs ...businessTrace) {
	t.Helper()
	if svc == nil || !proto.HasExtension(svc.Options(), arch.E_Cell) {
		t.Fatal("missing service or cell declaration")
	}
	spec := proto.GetExtension(svc.Options(), arch.E_Cell).(*arch.CellOptions).GetBehavior()
	if spec == nil || !slices.Equal(spec.Terminal, terminal) {
		t.Fatalf("%s: expected behavior with terminal states %v, got %v", svc.FullName(), terminal, spec)
	}
	observed := make(map[businessStep]bool)
	states := make(map[string]bool)
	for _, run := range runs {
		if len(run.steps) == 0 || run.steps[0].source != spec.Initial {
			t.Fatalf("%s: expected initial state %q, got %v", svc.FullName(), spec.Initial, run.steps)
		}
		if len(terminal) > 0 && !slices.Contains(terminal, run.state) {
			t.Fatalf("%s: incomplete scenario %v", svc.FullName(), run.steps)
		}
		for _, step := range run.steps {
			observed[step] = true
			states[step.source], states[step.target] = true, true
		}
	}
	for _, edge := range spec.Transitions {
		step := businessStep{edge.Source, edge.Event, edge.Target}
		if !observed[step] {
			t.Errorf("%s: duplicate or unobserved transition %+v", svc.FullName(), step)
		}
		delete(observed, step)
	}
	for _, state := range spec.States {
		if !states[state] {
			t.Errorf("%s: duplicate or unobserved state %q", svc.FullName(), state)
		}
		delete(states, state)
	}
	if len(observed)+len(states) != 0 {
		t.Errorf("%s: undeclared transitions %v or states %v", svc.FullName(), observed, states)
	}
}

func checkCall(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Observe the committed value and optimistic version through the fixture's
// separate SQLite connection. Deleted rows are hidden by the public Get RPC.
func (r *businessTrace) row(t *testing.T, f *fixture, query, id, event, want string, version int, deleted bool) {
	t.Helper()
	var status, v int
	var value string
	checkCall(t, f.db.QueryRowContext(t.Context(), query, id).Scan(&status, &v, &value))
	if v != version || value != want || status != 1 && status != 2 || (status == 2) != deleted {
		t.Fatalf("%s: committed status=%d, version=%d, value=%q", event, status, v, value)
	}
	state := "active"
	if status == 2 {
		state = "deleted"
	}
	r.observe(event, state)
}

func TestWikiBehavior(t *testing.T) {
	f := newPublisher(t)
	ctx := biz.WithUser(t.Context(), biz.Account{Email: "owner@example.org"})
	spaces := service.NewSpaceService(f.deps.Space, f.work)
	item, err := spaces.CreateSpace(ctx, &space.CreateSpaceRequest{Space: &space.Space{Slug: "guide", Name: "Guide"}})
	checkCall(t, err)
	id := item.Id
	const readSpace = "SELECT status,version,name FROM spaces WHERE id=?"
	tr := businessTrace{state: "absent"}
	tr.row(t, f, readSpace, id, "CreateSpace", "Guide", 1, false)
	_, err = spaces.UpdateSpace(ctx, &space.UpdateSpaceRequest{
		Space:      &space.Space{Id: id, Version: item.Version, Name: "Field Guide"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
	})
	checkCall(t, err)
	tr.row(t, f, readSpace, id, "UpdateSpace", "Field Guide", 2, false)

	blueprint := traceBlueprint(t, ctx, f, id)
	manuscript, ref := traceSync(t, ctx, f, id)
	page := tracePage(t, ctx, f, id, ref)
	tracePublication(t, ctx, f, id)

	_, err = spaces.DeleteSpace(ctx, &space.DeleteSpaceRequest{Id: id})
	checkCall(t, err)
	tr.row(t, f, readSpace, id, "DeleteSpace", "Field Guide", 2, true)
	deleted := []string{"deleted"}
	checkBehavior(t, space.File_space_v1_space_proto.Services().ByName("SpaceService"), deleted, tr)
	checkBehavior(t, schema.File_metaschema_v1_metaschema_proto.Services().ByName("MetaSchemaService"), deleted, blueprint)
	checkBehavior(t, source.File_source_v1_source_proto.Services().ByName("SourceService"), nil, manuscript)
	checkBehavior(t, wiki.File_wiki_v1_wiki_proto.Services().ByName("WikiService"), deleted, page)
}

func traceBlueprint(t *testing.T, ctx context.Context, f *fixture, spaceID string) businessTrace {
	t.Helper()
	svc := service.NewMetaSchemaService(f.deps.MetaSchema, f.work)
	item, err := svc.CreateMetaSchema(ctx, &schema.CreateMetaSchemaRequest{
		MetaSchema: &schema.MetaSchema{SpaceId: spaceID, SchemaKey: "plants", Title: "Plants"},
	})
	checkCall(t, err)
	const query = "SELECT status,version,title FROM meta_schemas WHERE id=?"
	tr := businessTrace{state: "absent"}
	tr.row(t, f, query, item.Id, "CreateMetaSchema", "Plants", 1, false)
	_, err = svc.UpdateMetaSchema(ctx, &schema.UpdateMetaSchemaRequest{
		MetaSchema: &schema.MetaSchema{Id: item.Id, Version: item.Version, Title: "Trees"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}},
	})
	checkCall(t, err)
	tr.row(t, f, query, item.Id, "UpdateMetaSchema", "Trees", 2, false)
	_, err = svc.DeleteMetaSchema(ctx, &schema.DeleteMetaSchemaRequest{Id: item.Id})
	checkCall(t, err)
	tr.row(t, f, query, item.Id, "DeleteMetaSchema", "Trees", 2, true)
	return tr
}

func traceSync(t *testing.T, ctx context.Context, f *fixture, spaceID string) (businessTrace, string) {
	t.Helper()
	svc := service.NewSourceService(f.deps.Source, f.work)
	item, err := svc.CreateSource(ctx, &source.CreateSourceRequest{
		Source: &source.Source{SpaceId: spaceID, Name: "Notes", Config: map[string]string{"content": "Oak\n\nPine"}},
	})
	checkCall(t, err)
	tr := businessTrace{state: "absent"}
	const query = "SELECT sync_cursor FROM sources WHERE id=?"
	var cursor string
	checkCall(t, f.db.QueryRowContext(ctx, query, item.Id).Scan(&cursor))
	if cursor != "" {
		t.Fatal("new source already has a cursor")
	}
	tr.observe("CreateSource", "pending")
	for _, full := range []bool{false, false, true} {
		before := cursor
		response, err := svc.SyncSource(ctx, &source.SyncSourceRequest{Id: item.Id, FullSync: full})
		checkCall(t, err)
		checkCall(t, f.db.QueryRowContext(ctx, query, item.Id).Scan(&cursor))
		snap, err := f.Read(ctx, spaceID, item.Id, cursor)
		checkCall(t, err)
		if cursor == "" || response.SyncCursor != cursor || snap.Content != item.Config["content"] || snap.Cursor != cursor {
			t.Fatal("cursor does not identify the committed snapshot")
		}
		event := "SyncSource.saved"
		if response.SyncedCount == 0 {
			event = "SyncSource.unchanged"
		}
		if (response.SyncedCount != 0 && response.SyncedCount != 1) || (response.SyncedCount == 1) != (full || before != cursor) {
			t.Fatalf("unexpected sync count %d for full=%v", response.SyncedCount, full)
		}
		tr.observe(event, "synced")
	}
	return tr, item.Id + "@" + cursor
}

func tracePage(t *testing.T, ctx context.Context, f *fixture, spaceID, ref string) businessTrace {
	t.Helper()
	svc := service.NewWikiService(f.deps.WikiPage, f.work)
	page, err := svc.CreateWikiPage(ctx, &wiki.CreateWikiPageRequest{
		WikiPage: &wiki.WikiPage{SpaceId: spaceID, PageKey: "trees", Title: "Trees", MarkdownBody: "Oak", SourceRefs: []string{ref}},
	})
	checkCall(t, err)
	const query = "SELECT status,version,markdown_body FROM wiki_pages WHERE id=?"
	tr := businessTrace{state: "absent"}
	tr.row(t, f, query, page.Id, "CreateWikiPage", "Oak", 1, false)
	updated, err := svc.UpdateWikiPage(ctx, &wiki.UpdateWikiPageRequest{
		WikiPage:   &wiki.WikiPage{Id: page.Id, Version: page.Version, MarkdownBody: "Pine"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"markdown_body"}},
	})
	checkCall(t, err)
	if !slices.Equal(updated.SourceRefs, []string{ref + "#p2"}) {
		t.Fatal("incorrect paragraph citation")
	}
	tr.row(t, f, query, page.Id, "UpdateWikiPage", "Pine", 2, false)
	_, err = svc.DeleteWikiPage(ctx, &wiki.DeleteWikiPageRequest{Id: page.Id})
	checkCall(t, err)
	tr.row(t, f, query, page.Id, "DeleteWikiPage", "Pine", 2, true)
	return tr
}

// Refresh replaces each running row with its final record. A trigger in the
// isolated fixture retains the actual committed sequence without polling.
func tracePublication(t *testing.T, ctx context.Context, f *fixture, spaceID string) {
	t.Helper()
	checkCall(t, f.exec(ctx, `
        CREATE TABLE observed_runs(run_id TEXT, state TEXT);
        CREATE TRIGGER watch_run AFTER INSERT ON refresh_runs BEGIN
            INSERT INTO observed_runs VALUES(NEW.id,NEW.state);
        END;
        CREATE TRIGGER offline BEFORE INSERT ON audit_log WHEN NEW.action='publish'
        BEGIN SELECT RAISE(ABORT,'audit offline'); END;`))

	// The generated handlers delegate these custom RPCs to Workspace.
	refresher := service.NewRefreshService(nil, f.work)
	search := service.NewRetrievalService(nil, f.work)
	var runs, compilations, queries []businessTrace
	audit := businessTrace{state: "empty"}
	for _, name := range []string{"offline", "publish", "unchanged", "partial"} {
		if name == "publish" {
			checkCall(t, f.exec(ctx, "DROP TRIGGER offline"))
		}
		if name == "partial" {
			remote := tenant(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
			scenario{t, f, spaceID}.connect("help", remote.URL, "/")
		}
		before := scenario{t, f, spaceID}.generation()
		reply, err := refresher.TriggerRefresh(ctx, &refresh.TriggerRefreshRequest{SpaceId: spaceID})
		checkCall(t, err)
		run, compiler, pages := traceCompilation(t, ctx, f, spaceID, name, reply, &audit)
		runs = append(runs, run)
		after := scenario{t, f, spaceID}.generation()
		if name == "unchanged" {
			if after != before || len(compiler.steps) != 0 {
				t.Fatal("no-op refresh published a new generation")
			}
			continue
		}
		if name == "offline" && after != before || name != "offline" && after != before+1 {
			t.Fatal("unexpected publication generation", name, before, after)
		}
		compilations = append(compilations, compiler)
		queries = append(queries, traceSearch(t, ctx, search, spaceID, pages))
	}
	checkBehavior(t, refresh.File_refresh_v1_refresh_proto.Services().ByName("RefreshService"), []string{"succeeded", "partial", "failed"}, runs...)
	checkBehavior(t, compilerv1.File_compiler_v1_compiler_proto.Services().ByName("CompilerService"), []string{"published", "rolledBack"}, compilations...)
	checkBehavior(t, retrieval.File_retrieval_v1_retrieval_proto.Services().ByName("RetrievalService"), []string{"hit", "miss"}, queries...)
	checkBehavior(t, auditv1.File_audit_v1_audit_proto.Services().ByName("AuditService"), nil, audit)
}

// Match the refresh state sequence to the committed page, pointer and audit rows.
func traceCompilation(t *testing.T, ctx context.Context, f *fixture, spaceID, name string,
	reply *refresh.TriggerRefreshResponse, audit *businessTrace,
) (businessTrace, businessTrace, int) {
	t.Helper()
	run := businessTrace{state: "pending"}
	var records, finish string
	checkCall(t, f.db.QueryRowContext(ctx, `SELECT group_concat(state, ',' ORDER BY rowid)
            FROM observed_runs WHERE run_id=?`, reply.RunId).Scan(&records))
	var changed int
	var reason string
	checkCall(t, f.db.QueryRowContext(ctx, `SELECT state,changed_count,error_summary
            FROM refresh_runs WHERE space_id=? AND id=?`, spaceID, reply.RunId).Scan(&finish, &changed, &reason))
	start, end, ok := strings.Cut(records, ",")
	if !ok || start != "running" || end != finish || finish != reply.State {
		t.Fatalf("refresh writes %q, reply %q", records, reply.State)
	}
	run.observe("TriggerRefresh", start)

	// Observe both sides of the transaction. A rejected audit write
	// must leave no generated page, publication pointer or audit row.
	var pages, pointers, entries, matches int
	checkCall(t, f.db.QueryRowContext(ctx, `SELECT
            (SELECT count(*) FROM wiki_pages WHERE space_id=? AND status=1),
            (SELECT count(*) FROM publications),
            count(*), count(*) FILTER(WHERE target_id=?)
            FROM audit_log WHERE action='publish' AND space_id=?`, spaceID, reply.RunId, spaceID).Scan(&pages, &pointers, &entries, &matches))
	compiler := businessTrace{state: "pending"}
	if name == "unchanged" {
		// The skipped compilation is not a committed publish or an audit event.
		if finish != "succeeded" || changed != 0 || pages != 1 || pointers != 1 || entries != len(audit.steps) || matches != 0 {
			t.Fatal("empty refresh wrote a publication", reply, entries, matches)
		}
		run.observe("finish.success", finish)
		return run, compiler, pages
	}
	switch finish {
	case "failed":
		if name != "offline" || !strings.Contains(reason, "audit offline") || changed != 0 || pages != 0 || pointers != 0 || entries != 0 {
			t.Fatalf("unexpected rollback: %s, %d pages, %d pointers, %d records", reason, pages, pointers, entries)
		}
		run.observe("finish.failure", finish)
		compiler.observe("CompileSpace.rollback", "rolledBack")
	case "succeeded", "partial":
		if name == "offline" || pages != 1 || pointers != 1 || matches != 1 || entries != len(audit.steps)+1 ||
			(name == "publish" && changed != 1) {
			t.Fatalf("unexpected publish: changed=%d, pages=%d, pointers=%d, records=%d", changed, pages, pointers, entries)
		}
		if finish == "partial" {
			if name != "partial" || changed != 0 || reason == "" {
				t.Fatal("inconsistent partial refresh", reply, reason)
			}
			run.observe("finish.partial", finish)
		} else {
			run.observe("finish.success", finish)
		}
		compiler.observe("CompileSpace.commit", "published")
		audit.observe("RecordAudit.publish", "nonempty")
	default:
		t.Fatalf("unexpected final state %s", finish)
	}
	return run, compiler, pages
}

func traceSearch(t *testing.T, ctx context.Context, search *service.RetrievalService, spaceID string, pages int) businessTrace {
	t.Helper()
	results, err := search.SearchKnowledge(ctx, &retrieval.SearchKnowledgeRequest{SpaceId: spaceID, Query: "Pine"})
	checkCall(t, err)
	if len(results.Hits) != pages {
		t.Fatalf("search returned %d results for %d pages", len(results.Hits), pages)
	}
	query := businessTrace{state: "pending"}
	if len(results.Hits) == 0 {
		query.observe("SearchKnowledge.empty", "miss")
	} else {
		if results.Hits[0].Snippet != "Pine" {
			t.Fatal("unexpected search snippet")
		}
		query.observe("SearchKnowledge.found", "hit")
	}
	return query
}
