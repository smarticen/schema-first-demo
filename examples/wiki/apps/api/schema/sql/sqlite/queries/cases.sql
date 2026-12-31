-- name: CaseAccess :one
SELECT id,label,instr(','||scopes||',',',case:review,')>0 AS can_review FROM active_case_grants
WHERE id=(SELECT id FROM agent_tokens WHERE digest=?) AND active_case_grants.space_id=? AND folder_id=?
  AND instr(','||scopes||',',','||sqlc.arg(scope)||',')>0;

-- name: ReviewCaseGrant :one
SELECT id,label,folder FROM active_case_grants
WHERE id=? AND space_id=? AND folder_id=? AND instr(','||scopes||',',','||sqlc.arg(scope)||',')>0
  AND instr(','||scopes||',',',case:review,')>0;
