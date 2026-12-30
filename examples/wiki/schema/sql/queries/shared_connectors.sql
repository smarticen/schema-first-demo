-- name: ConnectorItems :many
SELECT external_id,source_id,remote_cursor,container,kind,state FROM connector_items WHERE parent_id=sqlc.arg('parent_id') ORDER BY external_id;

-- name: ConnectorOwner :one
SELECT parent_id FROM connector_items WHERE source_id=sqlc.arg('source_id');

-- name: ConnectorIssues :many
SELECT external_id,detail,updated_at FROM connector_issues WHERE parent_id=sqlc.arg('parent_id') ORDER BY external_id LIMIT 100;

-- name: ResolveParentIssue :exec
DELETE FROM connector_issues WHERE parent_id=sqlc.arg('parent_id') AND external_id=sqlc.arg('external_id');

-- name: RetireMirror :exec
UPDATE connector_items SET state='withdrawn' WHERE source_id=sqlc.arg('source_id');

-- name: RemoveParentIssues :exec
DELETE FROM connector_issues WHERE parent_id=sqlc.arg('parent_id');

-- name: MissingRawIndex :many
SELECT s.id,s.space_id,s.sync_cursor FROM sources s WHERE s.status=1 AND s.sync_cursor<>'' AND s.space_id=sqlc.arg('space_id')
AND NOT EXISTS(SELECT 1 FROM search_chunks c WHERE c.space_id=s.space_id AND c.channel='raw' AND c.subject=s.id);

-- name: UnindexedCurrent :many
SELECT page_key FROM wiki_pages w WHERE w.space_id=sqlc.arg('space_id') AND w.archived=0 AND w.status=1 AND NOT EXISTS(SELECT 1 FROM search_chunks c WHERE c.space_id=w.space_id AND c.channel='wiki' AND c.subject=w.page_key);

-- name: MirrorFiles :many
SELECT i.external_id,coalesce(f.parser,''),coalesce(f.digest,'') FROM connector_items i
JOIN sources s ON s.id=i.source_id
LEFT JOIN file_revisions f ON f.space_id=s.space_id AND f.source_id=s.id AND f.cursor=s.sync_cursor
WHERE i.parent_id=sqlc.arg('parent_id') AND i.state='active';

-- name: RemoteIdentity :one
SELECT original_digest,ordinal FROM observed_heads WHERE source_id=sqlc.arg('source_id') AND external_id=sqlc.arg('external_id') AND revision=sqlc.arg('revision');

-- name: SaveReceipt :exec
INSERT INTO raw_receipts(source_id,external_id,revision,space_id,digest,filename) VALUES(sqlc.arg('source_id'),sqlc.arg('external_id'),sqlc.arg('revision'),sqlc.arg('space_id'),sqlc.arg('digest'),sqlc.arg('filename'))
ON CONFLICT(source_id,external_id,revision,digest) DO NOTHING;

-- name: NoteRemote :exec
INSERT INTO observed_heads(source_id,external_id,revision,original_digest,ordinal) VALUES(sqlc.arg('source_id'),sqlc.arg('external_id'),sqlc.arg('revision'),sqlc.arg('original_digest'),sqlc.arg('ordinal'))
ON CONFLICT(source_id,external_id,revision) DO UPDATE SET ordinal=excluded.ordinal
WHERE observed_heads.ordinal=0 AND excluded.ordinal>0 AND observed_heads.original_digest=excluded.original_digest;

-- name: RemoteDigest :one
SELECT h.original_digest,p.digest,h.ordinal,
    CAST((SELECT max(o.ordinal) FROM observed_heads o WHERE o.source_id=h.source_id AND o.external_id=h.external_id) AS BIGINT) AS latest_ordinal
FROM observed_heads h JOIN observed_parses p USING(source_id,external_id,revision)
WHERE h.source_id=sqlc.arg('source_id') AND h.external_id=sqlc.arg('external_id') AND h.revision=sqlc.arg('revision') AND p.parser=sqlc.arg('parser');

-- name: VisibleConnectorItems :many
SELECT c.external_id,c.source_id,c.remote_cursor,c.container,c.kind,c.state
FROM connector_items c JOIN sources s ON s.id=c.source_id AND s.status=1
JOIN sources p ON p.id=c.parent_id AND p.space_id=s.space_id AND p.status=1
WHERE c.parent_id=sqlc.arg('parent_id') AND c.state='active'
  AND c.source_id NOT IN (SELECT source_id FROM access_suspended_documents)
  AND NOT EXISTS (SELECT 1 FROM connector_items parent
    WHERE parent.parent_id=c.parent_id AND parent.external_id=c.container
      AND (parent.state<>'active' OR parent.source_id IN (SELECT source_id FROM access_suspended_documents)))
ORDER BY c.external_id;

-- name: VisibleConnectorIssues :many
SELECT p.external_id,p.detail,p.updated_at FROM connector_issues p
WHERE p.parent_id=sqlc.arg('parent_id') AND NOT EXISTS (
  SELECT 1 FROM connector_items c WHERE c.parent_id=p.parent_id AND c.external_id=p.external_id
    AND (c.state<>'active' OR c.source_id IN (SELECT source_id FROM access_suspended_documents)))
ORDER BY p.external_id LIMIT 100;

-- name: TrackInboundEdit :exec
INSERT INTO schema_inbound_edits(space_id,source_schema,consumer_schema,slot_kind,owner_id,slot_id)
VALUES(sqlc.arg('space_id'),sqlc.arg('source_schema'),sqlc.arg('consumer_schema'),sqlc.arg('slot_kind'),sqlc.arg('owner_id'),sqlc.arg('slot_id'));

-- name: PendingInboundEdits :many
SELECT consumer_schema,slot_kind,owner_id,slot_id FROM schema_inbound_edits
WHERE space_id=sqlc.arg('space_id') AND source_schema=sqlc.arg('source_schema') ORDER BY consumer_schema,slot_kind,owner_id,slot_id;

-- name: ForgetInboundEdits :exec
DELETE FROM schema_inbound_edits WHERE space_id=sqlc.arg('space_id') AND source_schema=sqlc.arg('source_schema');
