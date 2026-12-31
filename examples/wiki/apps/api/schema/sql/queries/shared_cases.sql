-- name: GrantCase :exec
INSERT INTO case_grants(token_id,folder_id) VALUES(sqlc.arg('token_id'),sqlc.arg('folder_id'));

-- name: CaseDocument :one
SELECT c.item_id,coalesce(l.parent,c.deleted_folder,''),coalesce(s.sync_cursor,'') FROM case_documents c
LEFT JOIN library_items l ON l.id=c.item_id AND l.space_id=c.space_id AND l.kind='doc'
LEFT JOIN sources s ON s.id=l.id AND s.space_id=c.space_id AND s.status=1
WHERE c.space_id=sqlc.arg('space_id') AND c.origin=sqlc.arg('origin') AND c.case_id=sqlc.arg('case_id');

-- name: NewCase :exec
INSERT INTO case_documents(space_id,origin,case_id,item_id) VALUES(sqlc.arg('space_id'),sqlc.arg('origin'),sqlc.arg('case_id'),sqlc.arg('item_id'));

-- name: CaseEvent :one
SELECT payload_digest,cursor FROM case_events WHERE space_id=sqlc.arg('space_id') AND origin=sqlc.arg('origin') AND case_id=sqlc.arg('case_id') AND event_id=sqlc.arg('event_id');

-- name: AddCaseEvent :exec
INSERT INTO case_events(space_id,origin,case_id,event_id,payload_digest,cursor,token_id) VALUES(sqlc.arg('space_id'),sqlc.arg('origin'),sqlc.arg('case_id'),sqlc.arg('event_id'),sqlc.arg('payload_digest'),sqlc.arg('cursor'),sqlc.arg('token_id'));

-- name: CaseProposal :one
SELECT id,token_id,payload_digest,decision
FROM case_reviews WHERE space_id=sqlc.arg('space_id') AND origin=sqlc.arg('origin') AND case_id=sqlc.arg('case_id') AND event_id=sqlc.arg('event_id');

-- name: ProposeCase :exec
INSERT INTO case_reviews(id,space_id,origin,case_id,event_id,token_id,payload_digest,payload)
VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('origin'),sqlc.arg('case_id'),sqlc.arg('event_id'),sqlc.arg('token_id'),sqlc.arg('payload_digest'),sqlc.arg('payload'));

-- name: PendingCase :one
SELECT id,token_id,origin,case_id,event_id,payload_digest,payload,submitted_at
FROM case_reviews WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id') AND decision='pending';

-- name: PendingCases :many
SELECT id FROM case_reviews WHERE space_id=sqlc.arg('space_id') AND id>sqlc.arg('id') AND decision='pending'
ORDER BY id LIMIT sqlc.arg('limit');

-- name: DecideCase :one
UPDATE case_reviews SET decision=sqlc.arg('decision'),reviewer=sqlc.arg('reviewer'),decided_at=unixepoch(),payload=''
WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id') AND payload_digest=sqlc.arg('payload_digest') AND decision='pending'
RETURNING id;
