package biz

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	queries "example.com/wiki/internal/queries"

	_ "modernc.org/sqlite"
)

func TestQueryCountRange(t *testing.T) {
	for _, n := range []int64{0, 1, math.MaxInt32} {
		if got, err := queryCount(n, nil); int64(got) != n || err != nil {
			t.Fatalf("count %d returned %d, %v", n, got, err)
		}
	}
	for _, n := range []int64{-1, math.MaxInt32 + 1, math.MaxInt64} {
		if got, err := groupCounts([]queries.GroupStatsRow{{SchemaID: "a", Count: 1}, {SchemaID: "b", Count: n}}, nil); err == nil || got != nil {
			t.Fatalf("accepted count %d or leaked a partial result %v", n, got)
		}
	}
	if got, err := queryCount(-1, sql.ErrNoRows); !errors.Is(err, sql.ErrNoRows) || got != 0 {
		t.Fatalf("lost the SQL error, got %d, %v", got, err)
	}
}

func TestWikiQueryHelpers(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.Exec(`CREATE TABLE items(k TEXT PRIMARY KEY, v TEXT NOT NULL); INSERT INTO items VALUES('a','1'),('b','2');`); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rows := readRows([]string{"a", "b", ""}, nil)
	read := func(v string) (string, error) {
		if v == "" {
			return "", errors.New("invalid key")
		}
		return v, nil
	}
	if partial, err := collect(rows, read); err == nil || len(partial) != 2 || partial[0] != "a" || partial[1] != "b" {
		t.Fatalf("partial conversion = (%v,%v)", partial, err)
	}
	if discarded, err := scanList(rows, read, false); err == nil || discarded != nil {
		t.Fatalf("failed conversion = (%v,%v)", discarded, err)
	}
	set, err := querySet([]string{"a", "b"}, nil)
	if err != nil || !set["a"] || !set["b"] || set["c"] {
		t.Fatalf("StringSet = (%v,%v)", set, err)
	}
	m, err := groupCounts([]queries.GroupStatsRow{{SchemaID: "a", Count: 1}, {SchemaID: "b", Count: 2}}, nil)
	if err != nil || m["a"] != 1 || m["b"] != 2 {
		t.Fatalf("Map = (%v,%v)", m, err)
	}
	sentinel := errors.New("missing")
	if _, err := stringOr(sentinel)("", sql.ErrNoRows); !errors.Is(err, sentinel) {
		t.Fatalf("OneOr expected sentinel, got %v", err)
	}
	zero, err := stringOr(nil)("", sql.ErrNoRows)
	if err != nil || zero != "" {
		t.Fatalf("OneOrZero = (%q, %v)", zero, err)
	}
	if err := modifyOne(db.ExecContext(ctx, "UPDATE items SET v=? WHERE k=?", "9", "missing")); !errors.Is(err, Denied()) {
		t.Fatalf("modifyOne miss expected denial, got %v", err)
	}
	if err := modifyOne(db.ExecContext(ctx, "UPDATE items SET v=? WHERE k=?", "9", "a")); err != nil {
		t.Fatalf("ModifyOne hit failed: %v", err)
	}

	now := time.Unix(1700000000, 123).UTC()
	stamp := contractTimestamp(now)
	if stamp.Seconds != now.Unix() || stamp.Nanos != 123 {
		t.Fatalf("unexpected timestamp: %+v", stamp)
	}
}
