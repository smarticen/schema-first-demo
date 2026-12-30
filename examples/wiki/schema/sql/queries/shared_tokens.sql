-- name: AgentTokens :many
SELECT t.id,t.label,t.scopes,t.expires,coalesce(c.folder_id,'') FROM agent_tokens t LEFT JOIN case_grants c ON c.token_id=t.id WHERE t.space_id=sqlc.arg('space_id') AND t.expires>unixepoch() ORDER BY t.expires DESC;

-- name: RevokeAgent :exec
DELETE FROM agent_tokens WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id');

-- name: RevokeMedia :exec
DELETE FROM media_grants WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id') AND cursor=sqlc.arg('cursor') AND asset_id=sqlc.arg('asset_id');

-- name: ShareMedia :exec
INSERT INTO media_grants(space_id,source_id,cursor,digest,asset_id) VALUES(sqlc.arg('space_id'),sqlc.arg('source_id'),sqlc.arg('cursor'),sqlc.arg('digest'),sqlc.arg('asset_id'));

-- name: VerifyMedia :one
SELECT 1 FROM media_grants WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id') AND cursor=sqlc.arg('cursor') AND digest=sqlc.arg('digest') AND asset_id=sqlc.arg('asset_id');

-- name: ClearShares :exec
DELETE FROM media_grants WHERE space_id=sqlc.arg('space_id') AND source_id=sqlc.arg('source_id');
