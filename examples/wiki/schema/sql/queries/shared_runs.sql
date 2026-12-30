-- name: StartRefreshRun :exec
INSERT INTO refresh_runs(id,space_id,phase,state,started_at) VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('phase'),sqlc.arg('state'),sqlc.arg('started_at'));

-- name: SetSourceProgress :execresult
UPDATE refresh_runs SET source_results=sqlc.arg('source_results') WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND state='running';

-- name: SetRunPhase :execresult
UPDATE refresh_runs SET phase=sqlc.arg('phase') WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND state='running';

-- name: CheckpointRun :execresult
UPDATE refresh_runs SET changed_count=sqlc.arg('changed_count'),withdrawn_count=sqlc.arg('withdrawn_count'),publication_count=publication_count+1,phase='publish'
WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND state='running' AND publication_count=sqlc.arg('publication_count');

-- name: RecoverFences :exec
UPDATE publication_fences SET active_run='' WHERE EXISTS
(SELECT 1 FROM refresh_runs WHERE id=active_run AND space_id=publication_fences.space_id AND state='running');

-- name: RecoverRuns :exec
UPDATE refresh_runs SET state=CASE WHEN publication_count>0 THEN 'partial' ELSE 'failed' END,
    finished_at=sqlc.arg('finished_at'),error_summary=sqlc.arg('error_summary'),failed_count=(SELECT count(*) FROM refresh_failures WHERE run_id=refresh_runs.id)
WHERE state='running';

-- name: RecordRefreshFailure :exec
INSERT INTO refresh_failures(run_id,source_id) VALUES(sqlc.arg('run_id'),sqlc.arg('source_id'));

-- name: ListRefreshRuns :many
SELECT id,space_id,phase,state,changed_count,failed_count,error_summary,started_at,finished_at,
       withdrawn_count,publication_count,source_results
FROM refresh_runs WHERE space_id=sqlc.arg('space_id') ORDER BY started_at DESC,id DESC LIMIT sqlc.arg('limit');

-- name: ListFailedSources :many
SELECT source_id FROM refresh_failures WHERE run_id=sqlc.arg('run_id');

-- name: IssueEmailAction :execresult
INSERT INTO email_actions(email,purpose,digest,expires) SELECT email,sqlc.arg('purpose'),sqlc.arg('digest'),unixepoch()+1800 FROM accounts WHERE accounts.email=sqlc.arg('email') ON CONFLICT(email,purpose) DO UPDATE SET digest=excluded.digest,expires=excluded.expires WHERE email_actions.expires<=unixepoch()+1770;

-- name: ConsumeEmailAction :one
DELETE FROM email_actions WHERE digest=sqlc.arg('digest') AND purpose=sqlc.arg('purpose') AND expires>unixepoch() RETURNING email;

-- name: ResetVerifier :exec
UPDATE accounts SET verifier=sqlc.arg('verifier') WHERE email=sqlc.arg('email');

-- name: PromoteQueuedRun :execresult
UPDATE refresh_runs SET phase='sync' WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND state='running' AND phase='queued';

-- name: AbandonRun :exec
UPDATE refresh_runs SET state=CASE WHEN publication_count>0 THEN 'partial' ELSE 'failed' END,
    finished_at=sqlc.arg('finished_at'),error_summary=sqlc.arg('error_summary'),failed_count=(SELECT count(*) FROM refresh_failures WHERE run_id=refresh_runs.id)
WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND state='running';
