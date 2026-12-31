package integration

import (
	"context"
	"fmt"
	"testing"
)

func (f *fixture) statement(sqlite, postgres string) string {
	if f.db.postgres {
		return postgres
	}
	return sqlite
}

// All trigger fragments below are test constants. Keep the failure inside
// the database transaction so rollback and retries exercise real writes.
func (f *fixture) rejectWrite(ctx context.Context, name, event, table, condition, reason string) error {
	if f.db.postgres {
		return f.exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$
  BEGIN
    IF %s THEN RAISE EXCEPTION '%s'; END IF;
    RETURN NEW;
  END;
  $$;
  CREATE TRIGGER %s BEFORE %s ON %s FOR EACH ROW EXECUTE FUNCTION %s()`, name, condition, reason, name, event, table, name))
	}
	return f.exec(ctx, fmt.Sprintf("CREATE TRIGGER %s BEFORE %s ON %s WHEN %s BEGIN SELECT RAISE(ABORT,'%s'); END", name, event, table, condition, reason))
}

func (f *fixture) dropTrigger(ctx context.Context, name, table string) error {
	return f.exec(ctx, "DROP TRIGGER "+name+f.statement("", " ON "+table))
}

func (f *fixture) watchRuns(ctx context.Context) error {
	return f.exec(ctx, f.statement(`
 CREATE TABLE observed_runs(run_id TEXT,state TEXT);
 CREATE TRIGGER watch_run AFTER INSERT ON refresh_runs BEGIN
  INSERT INTO observed_runs VALUES(NEW.id,NEW.state);
 END;`, `
 CREATE TABLE observed_runs(rowid BIGINT GENERATED ALWAYS AS IDENTITY,run_id TEXT,state TEXT);
 CREATE FUNCTION watch_run() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
   INSERT INTO observed_runs(run_id,state) VALUES(NEW.id,NEW.state);
   RETURN NEW;
 END;
 $$;
 CREATE TRIGGER watch_start AFTER INSERT ON refresh_runs FOR EACH ROW EXECUTE FUNCTION watch_run();
 CREATE TRIGGER watch_finish AFTER UPDATE OF state ON refresh_runs
 FOR EACH ROW WHEN (NEW.state IS DISTINCT FROM OLD.state) EXECUTE FUNCTION watch_run();`))
}

// SQLite replaces the running record on completion. PostgreSQL updates it.
func (f *fixture) finishEvent() string {
	return f.statement("INSERT", "UPDATE OF state")
}

func (f *fixture) writeCaseRefs(ctx context.Context, refs, source, cursor string) error {
	_, err := f.db.ExecContext(ctx, f.statement(
		`UPDATE source_metadata SET attributes=json_set(attributes,'$."@case"','true','$."@upstream"',?) WHERE source_id=? AND cursor=?`,
		`UPDATE source_metadata SET attributes=(attributes::jsonb || jsonb_build_object('@case','true'::text,'@upstream',?::text))::text WHERE source_id=? AND cursor=?`), refs, source, cursor)
	return err
}

func (f *fixture) updateContent(ctx context.Context, id, content string) error {
	_, err := f.db.ExecContext(ctx, f.statement(
		`UPDATE sources SET config=json_set(config,'$.content',?) WHERE id=?`,
		`UPDATE sources SET config=jsonb_set(config::jsonb,'{content}',to_jsonb(?::text))::text WHERE id=?`), content, id)
	return err
}

func TestDatabaseMigration(t *testing.T) {
	f := newTestData(t)
	ctx := t.Context()
	want := f.statement("sqlite", "postgres")
	if got := f.deps.Statements.Dialect(); got != want {
		t.Fatalf("selected database %s, expected %s", got, want)
	}
	// Calls exercise both the migration's scalar expressions and the
	// publication triggers independently of service-level validation.
	var numeric, truth, word string
	checkCall(t, f.db.QueryRowContext(ctx, `SELECT json_extract('{"n":17}','$.n'),
 json_extract('{"flag":true}','$.flag'),json_extract('{"flag":"true"}','$.flag')`).Scan(&numeric, &truth, &word))
	if numeric != "17" || truth != "1" || word != "true" {
		t.Fatalf("JSON scalar mismatch: %s %s %s", numeric, truth, word)
	}
	checkCall(t, f.exec(ctx, `INSERT INTO spaces(id,slug,created_at,updated_at) VALUES('s','test','','')`))
	checkCall(t, f.exec(ctx, `INSERT INTO sources(id,space_id,created_at,updated_at) VALUES('a','s','','')`))
	checkCall(t, f.exec(ctx, `INSERT INTO wiki_pages(id,space_id,created_at,updated_at,source_refs,entries) VALUES('p','s','','','["a@v1#part","b@v1#part"]','[{"id":"k","text":"kept","evidence":["a@v1#part"]}]')`))
	checkCall(t, f.exec(ctx, `UPDATE sources SET sync_cursor='v1' WHERE id='a'`))
	checkCall(t, f.exec(ctx, `DELETE FROM source_obligations WHERE source_id='a'`))
	var entry, body string
	checkCall(t, f.db.QueryRowContext(ctx, `SELECT entry_id,body FROM surviving_page_groups WHERE id='p'`).Scan(&entry, &body))
	if entry != "k" || body != "kept" {
		t.Fatal(entry, body)
	}
	checkCall(t, f.exec(ctx, `UPDATE sources SET status=2 WHERE id='a'`))
	var remaining int
	checkCall(t, f.db.QueryRowContext(ctx, `SELECT count(*) FROM deliverable_pages WHERE id='p'`).Scan(&remaining))
	if remaining != 0 {
		t.Fatal("withdrawing the last live reference left an accessible page")
	}
}
