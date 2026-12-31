-- name: GetAuthorizedAgent :one
SELECT t.id FROM agent_tokens t JOIN spaces s ON s.id=t.space_id WHERE s.status=1 AND t.digest=$1 AND s.id=$2 AND strpos(','||t.scopes||',',','||$3||',')>0 AND t.expires>unixepoch();

-- name: SpaceSummaries :many
SELECT s.id,s.name,m.role,(SELECT count(*) FROM members WHERE space_id=s.id),
  CAST(greatest(s.updated_at,coalesce((SELECT max(updated_at) FROM wiki_pages WHERE space_id=s.id AND status=1),''),
  coalesce((SELECT max(updated_at) FROM sources WHERE space_id=s.id AND status=1),'')) AS TEXT) AS latest,
  p.email IS NOT NULL AS personal,s.description
FROM spaces s JOIN members m ON m.space_id=s.id LEFT JOIN personal_spaces p ON p.space_id=s.id AND p.email=m.email
WHERE m.email=$1 AND s.status=1 ORDER BY personal DESC,latest DESC,s.id;

-- name: VerifyAgent :one
SELECT EXISTS(SELECT 1 FROM agent_tokens WHERE space_id=$1 AND digest=$2 AND expires>unixepoch() AND strpos(','||scopes||',',','||$3||',')>0);
