-- name: ClearEvidence :exec
DELETE FROM entry_evidence WHERE space_id=sqlc.arg('space_id') AND page_key=sqlc.arg('page_key');

-- name: AddChange :exec
INSERT INTO page_changes(space_id,run_id,page_key,entry_id,operation,reason) VALUES(sqlc.arg('space_id'),sqlc.arg('run_id'),sqlc.arg('page_key'),sqlc.arg('entry_id'),sqlc.arg('operation'),sqlc.arg('reason'));

-- name: Changes :many
SELECT run_id,page_key,entry_id,operation,reason FROM page_changes c WHERE c.space_id=sqlc.arg('space_id')
  AND NOT EXISTS(SELECT 1 FROM access_suspended_pages p WHERE p.space_id=c.space_id AND p.page_key=c.page_key)
ORDER BY id DESC LIMIT 100;

-- name: ClearIssues :exec
DELETE FROM governance_issues WHERE space_id=sqlc.arg('space_id');

-- name: AddIssue :exec
INSERT INTO governance_issues(space_id,kind,page_key,source_id,schema_id,detail,evidence) VALUES(sqlc.arg('space_id'),sqlc.arg('kind'),sqlc.arg('page_key'),sqlc.arg('source_id'),sqlc.arg('schema_id'),sqlc.arg('detail'),sqlc.arg('evidence'));

-- name: GovernanceStale :many
SELECT page_key,schema_id,CAST(title AS TEXT) AS title,updated_at FROM deliverable_pages
WHERE space_id=sqlc.arg('space_id') AND status=1 AND archived=0 AND julianday(updated_at)<julianday(CAST(sqlc.arg(cutoff) AS TEXT))
ORDER BY updated_at,page_key;

-- name: GovernanceRefreshProblems :many
SELECT s.id,s.name,s.source_type,s.sync_cursor,r.state,CAST(coalesce(json_extract(s.config,'$."@parent"'),'') AS TEXT) AS metadata
FROM refresh_runs r JOIN refresh_failures f ON f.run_id=r.id
JOIN sources s ON s.id=f.source_id AND s.space_id=r.space_id AND s.status=1
WHERE s.id NOT IN (SELECT source_id FROM access_suspended_documents)
  AND r.space_id=sqlc.arg('space_id') AND r.state IN ('failed','partial')
  AND coalesce(json_extract(s.config,'$.paused'),'')<>'true'
  AND r.id=(SELECT id FROM refresh_runs WHERE space_id=r.space_id AND state IN ('failed','partial','succeeded')
    ORDER BY started_at DESC,id DESC LIMIT 1)
  AND julianday(s.updated_at)<=julianday(r.finished_at)
ORDER BY s.id;

-- name: GovernanceHasFacts :one
SELECT EXISTS (
  SELECT 1 FROM declaration_observations v
  JOIN sources s ON s.id=v.source_id AND s.sync_cursor=v.cursor
  WHERE s.space_id=sqlc.arg('space_id') AND s.status=1
);

-- name: RetryConnectorIssues :many
SELECT external_id FROM connector_issues WHERE parent_id=sqlc.arg('parent_id') ORDER BY external_id;
