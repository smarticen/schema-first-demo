package integration

import (
	"strings"
	"testing"
)

// The opposing source need not have a page of its own or appear in a
// selected channel. Losing part of its observation is not a withdrawal.
func TestIncompleteObservationCannotResolveConflict(t *testing.T) {
	s := example(t)
	ctx := s.Context()
	_, original, topic := s.textQuestion()
	independent := s.source("独立材料", factBlock(switchClaim(topic, "R2", "开")), nil, nil)
	rival := s.source("反例", factBlock(switchClaim(topic, "R2", "关")), nil, nil)
	s.refresh("succeeded")
	query := switchRequest(topic, "R2")
	query.SourceId = original.ID.String()
	s.decision(query, "conflict", "")

	id := rival.ID.String()
	var cursor, name, kind, attrs string
	checkCall(t, s.db.QueryRowContext(ctx, `SELECT cursor,name,source_type,attributes
		FROM source_metadata WHERE source_id=?`, id).Scan(&cursor, &name, &kind, &attrs))
	_, err := s.db.ExecContext(ctx, "DELETE FROM source_metadata WHERE source_id=?", id)
	checkCall(t, err)
	s.decision(query, "pending", "")
	assertPendingPage(s, "settings/打印.md")
	_, err = s.db.ExecContext(ctx, `INSERT INTO source_metadata(source_id,cursor,name,source_type,attributes)
		VALUES(?,?,?,?,?)`, id, cursor, name, kind, attrs)
	checkCall(t, err)
	s.decision(query, "conflict", "")

	// Even syntactically valid copy metadata cannot turn an ordinary
	// declaration into a retelling, hiding its opposition to the answer.
	_, err = s.db.ExecContext(ctx, `UPDATE source_metadata SET attributes=
		json_set(attributes,'$."@case"','true','$."@upstream"','[]')
		WHERE source_id=? AND cursor=?`, id, cursor)
	checkCall(t, err)
	s.decision(query, "pending", "")
	_, err = s.db.ExecContext(ctx, "UPDATE source_metadata SET attributes=? WHERE source_id=? AND cursor=?", attrs, id, cursor)
	checkCall(t, err)
	s.decision(query, "conflict", "")

	// Simulate an interrupted restore with a current cursor for which
	// there is no immutable source_versions row. Keep foreign keys on.
	move := func(value string) {
		t.Helper()
		_, err := s.db.ExecContext(ctx, "UPDATE sources SET sync_cursor=? WHERE id=?", value, id)
		checkCall(t, err)
	}
	move("missing-original")
	s.decision(query, "pending", "")
	move("")
	s.decision(query, "pending", "")
	move(cursor)
	s.decision(query, "conflict", "")

	checkCall(t, s.work.DeleteSource(ctx, rival.ID))
	query.SourceId = independent.ID.String()
	s.decision(query, "certain", "开")
	checkCall(t, s.work.DeleteSource(ctx, independent.ID))
	query.SourceId = ""
	witness := s.decision(query, "certain", "开")
	if len(witness.Evidence) != 1 || !strings.HasPrefix(witness.Evidence[0], original.ID.String()+"@") {
		t.Fatal("expected only the independently surviving witness", witness)
	}
}

func assertPendingPage(s scenario, key string) {
	s.Helper()
	seen := false
	for _, entry := range s.read(key).Entries {
		for _, f := range entry.Facts {
			if f.Status != "pending" || f.Value != "" || len(f.Evidence) != 0 {
				s.Fatal("an incomplete inventory produced a page answer", f)
			}
			seen = true
		}
	}
	if !seen {
		s.Fatal("missing pending page decision")
	}
}
