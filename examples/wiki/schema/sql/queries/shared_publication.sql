-- name: PublicationFence :one
SELECT generation,input_generation FROM publication_fences WHERE space_id=sqlc.arg('space_id');

-- name: CommitGeneration :execresult
UPDATE publication_fences SET generation=generation+1,published_input=input_generation,active_run='' WHERE space_id=sqlc.arg('space_id') AND generation=sqlc.arg('generation') AND input_generation=sqlc.arg('input_generation') AND active_run=sqlc.arg('active_run') AND permission_epoch=sqlc.arg('permission_epoch');

-- name: InvalidateInput :exec
UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=sqlc.arg('space_id');

-- name: LiveSourceCount :one
SELECT count(*) FROM sources WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND status=1;

-- name: SourceScope :one
SELECT space_id FROM sources WHERE id=sqlc.arg('id') AND status=1;

-- name: LastSnapshot :many
SELECT id,sync_cursor FROM sources WHERE space_id=sqlc.arg('space_id') AND status=1 AND sync_cursor<>'';

-- name: SourceHealth :many
SELECT id FROM sources WHERE space_id=sqlc.arg('space_id') AND status=1 AND sync_cursor='' AND coalesce(json_extract(config,'$.paused'),'')<>'true';

-- name: PageDependencies :many
SELECT DISTINCT from_key FROM page_links WHERE space_id=sqlc.arg('space_id') AND to_key=sqlc.arg('to_key') AND kind='relation';

-- name: ScheduledSpaces :many
SELECT id,refresh_schedule FROM spaces WHERE status=1 AND refresh_schedule NOT IN ('','manual') ORDER BY id;

-- name: BeginPublication :execresult
UPDATE publication_fences SET active_run=sqlc.arg('active_run') WHERE space_id=sqlc.arg('space_id') AND active_run='';

-- name: EndPublication :exec
UPDATE publication_fences SET active_run='' WHERE space_id=sqlc.arg('space_id') AND active_run=sqlc.arg('active_run');

-- name: CutEpochs :one
SELECT generation,input_generation,permission_epoch,published_input FROM publication_fences WHERE space_id=sqlc.arg('space_id') AND EXISTS(SELECT 1 FROM spaces WHERE id=space_id AND status=1);
