package dbsnapshot

import (
	"database/sql"
	"testing"
)

func TestVirtualTableRoundTrip(t *testing.T) {
	open := func() *sql.DB {
		t.Helper()
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	db := open()
	_, err := db.Exec(`CREATE TABLE notes(id INTEGER PRIMARY KEY, content TEXT);
CREATE VIRTUAL TABLE lookup USING fts5(content);
CREATE TRIGGER publish AFTER INSERT ON notes BEGIN
 INSERT INTO lookup(rowid, content) VALUES (new.id, new.content);
END;`)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := IntrospectConn("notes", db)
	if err != nil {
		t.Fatal(err)
	}
	if len(schema.Tables) != 2 || schema.Tables[0].Name != "lookup" || schema.Tables[1].Name != "notes" {
		t.Errorf("unexpected dictionary tables %v", schema.Tables)
	}
	ddl, err := SQLiteDDL(db)
	if err != nil {
		t.Fatal(err)
	}
	target := open()
	if _, err := target.Exec(string(ddl)); err != nil {
		t.Fatalf("replay schema: %v\n%s", err, ddl)
	}
	if _, err := target.Exec("INSERT INTO notes VALUES (7,'hello world')"); err != nil {
		t.Fatal(err)
	}
	var rowID int
	err = target.QueryRow("SELECT rowid FROM lookup WHERE lookup MATCH 'world'").Scan(&rowID)
	if err != nil || rowID != 7 {
		t.Fatal(rowID, err)
	}
}
