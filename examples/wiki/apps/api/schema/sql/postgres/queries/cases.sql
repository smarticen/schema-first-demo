-- name: CaseAccess :one
SELECT id,label,strpos(','||scopes||',',',case:review,')>0 AS can_review FROM active_case_grants
WHERE id=(SELECT id FROM agent_tokens WHERE digest=$1) AND active_case_grants.space_id=$2 AND folder_id=$3
  AND strpos(','||scopes||',',','||$4||',')>0;

-- name: ReviewCaseGrant :one
SELECT id,label,folder FROM active_case_grants
WHERE id=$1 AND space_id=$2 AND folder_id=$3 AND strpos(','||scopes||',',','||$4||',')>0
  AND strpos(','||scopes||',',',case:review,')>0;
