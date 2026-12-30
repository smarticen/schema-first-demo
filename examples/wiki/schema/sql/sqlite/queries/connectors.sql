-- name: ParentIssue :exec
INSERT OR REPLACE INTO connector_issues(parent_id,external_id,detail) VALUES(?,?,?);

-- name: RegisterMirror :exec
INSERT OR REPLACE INTO connector_items(parent_id,external_id,source_id,remote_cursor,container,kind,state) VALUES(?,?,?,?,?,?,'active');

-- name: NoteParse :exec
INSERT OR IGNORE INTO observed_parses(source_id,external_id,revision,parser,digest) VALUES(?,?,?,?,?);
