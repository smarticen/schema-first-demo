-- name: GetAuthorizedAgent :one
SELECT t.id FROM agent_tokens t JOIN spaces s ON s.id=t.space_id WHERE s.status=1 AND t.digest=? AND s.id=? AND instr(','||t.scopes||',',','||sqlc.arg(scope)||',')>0 AND t.expires>unixepoch();

-- name: SpaceSummaries :many
SELECT s.id,s.name,m.role,(SELECT count(*) FROM members WHERE space_id=s.id),
  CAST(max(s.updated_at,coalesce((SELECT max(updated_at) FROM wiki_pages WHERE space_id=s.id AND status=1),''),
  coalesce((SELECT max(updated_at) FROM sources WHERE space_id=s.id AND status=1),'')) AS TEXT) AS latest,
  p.email IS NOT NULL AS personal,s.description
FROM spaces s JOIN members m ON m.space_id=s.id LEFT JOIN personal_spaces p ON p.space_id=s.id AND p.email=m.email
WHERE m.email=? AND s.status=1 ORDER BY personal DESC,latest DESC,s.id;

-- name: VerifyAgent :one
SELECT EXISTS(SELECT 1 FROM agent_tokens WHERE space_id=? AND digest=? AND expires>unixepoch() AND instr(','||scopes||',',','||sqlc.arg(scope)||',')>0);
