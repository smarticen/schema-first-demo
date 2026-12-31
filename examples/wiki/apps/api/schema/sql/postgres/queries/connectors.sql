-- name: ParentIssue :exec
INSERT INTO connector_issues(parent_id,external_id,detail) VALUES($1,$2,$3)
ON CONFLICT (parent_id,external_id) DO UPDATE SET detail=excluded.detail, updated_at=excluded.updated_at;

-- name: RegisterMirror :exec
INSERT INTO connector_items(parent_id,external_id,source_id,remote_cursor,container,kind,state) VALUES($1,$2,$3,$4,$5,$6,'active')
ON CONFLICT (parent_id,external_id) DO UPDATE SET source_id=excluded.source_id, remote_cursor=excluded.remote_cursor, container=excluded.container, kind=excluded.kind, state=excluded.state;

-- name: NoteParse :exec
INSERT INTO observed_parses(source_id,external_id,revision,parser,digest) VALUES($1,$2,$3,$4,$5)
ON CONFLICT DO NOTHING;
