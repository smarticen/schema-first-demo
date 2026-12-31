-- name: FrozenFacts :one
SELECT payload FROM published_evidence WHERE space_id=sqlc.arg('space_id');

-- name: PublishFacts :exec
INSERT INTO published_evidence(space_id,payload) VALUES(sqlc.arg('space_id'),sqlc.arg('payload')) ON CONFLICT(space_id) DO UPDATE SET payload=excluded.payload;

-- name: RecordedStatements :one
SELECT payload,issue FROM source_declarations WHERE source_id=sqlc.arg('source_id') AND cursor=sqlc.arg('cursor') AND parser=sqlc.arg('parser');

-- name: RawObservation :one
SELECT v.content,v.origin,v.asset,m.name,m.source_type,m.attributes FROM source_versions v JOIN source_metadata m ON m.source_id=v.source_id AND m.cursor=v.cursor WHERE v.source_id=sqlc.arg('source_id') AND v.cursor=sqlc.arg('cursor');

-- name: Observations :many
SELECT s.id,s.sync_cursor,CASE
  WHEN s.sync_cursor='' OR m.source_id IS NULL OR NOT EXISTS(SELECT 1 FROM source_versions v
    WHERE v.source_id=s.id AND v.cursor=s.sync_cursor) THEN 'missing'
  WHEN EXISTS(SELECT 1 FROM declaration_observations v
  WHERE v.source_id=s.id AND v.cursor=s.sync_cursor) THEN 'marked' ELSE '' END AS observation_kind,
  coalesce(m.attributes,'{}'),coalesce(d.payload,''),coalesce(d.issue,''),
  EXISTS(SELECT 1 FROM case_documents cd WHERE cd.space_id=s.space_id AND cd.item_id=s.id),
  EXISTS(SELECT 1 FROM unsettled_documents u WHERE u.space_id=s.space_id AND u.source_id=s.id),
  CASE WHEN m.source_id IS NULL AND NOT EXISTS(SELECT 1 FROM source_versions v WHERE v.source_id=s.id)
    AND NOT EXISTS(SELECT 1 FROM connector_items ci WHERE ci.source_id=s.id)
    AND coalesce(json_extract(s.config,'$."@parent"'),'')='' THEN s.source_type ELSE '' END AS root_type
FROM sources s LEFT JOIN source_metadata m ON m.source_id=s.id AND m.cursor=s.sync_cursor
LEFT JOIN source_declarations d ON d.source_id=s.id AND d.cursor=s.sync_cursor AND d.parser=sqlc.arg('parser')
WHERE s.space_id=sqlc.arg('space_id') AND s.status=1 AND (s.sync_cursor<>'' OR EXISTS(
  SELECT 1 FROM source_versions v WHERE v.source_id=s.id)) ORDER BY s.id;

-- name: MissingStatements :many
SELECT s.id,s.sync_cursor FROM sources s JOIN source_metadata m ON m.source_id=s.id AND m.cursor=s.sync_cursor
JOIN source_versions v ON v.source_id=s.id AND v.cursor=s.sync_cursor
LEFT JOIN source_declarations d ON d.source_id=s.id AND d.cursor=s.sync_cursor AND d.parser=sqlc.arg('parser')
WHERE s.space_id=sqlc.arg('space_id') AND s.status=1 AND s.sync_cursor<>'' AND d.source_id IS NULL;

-- name: PendingEvidence :many
SELECT source_id,document_id,revision,attempt,topic_id,detail FROM source_obligations WHERE space_id=sqlc.arg('space_id') ORDER BY source_id,document_id,revision,attempt;

-- name: CloseObligation :exec
DELETE FROM source_obligations WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id') AND document_id=sqlc.arg('document_id') AND revision=sqlc.arg('revision') AND attempt=sqlc.arg('attempt') AND topic_id=sqlc.arg('topic_id');

-- name: WithdrawObligations :exec
DELETE FROM source_obligations WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id');
