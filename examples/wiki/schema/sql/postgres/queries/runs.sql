-- name: FinishRefreshRun :execresult
UPDATE refresh_runs SET phase=$1,state=$2,failed_count=$3,error_summary=$4,finished_at=$5
WHERE id=$6 AND space_id=$7 AND state='running';

-- name: RecoverRetry :exec
INSERT INTO refresh_failures(run_id,source_id)
SELECT id,'*' FROM refresh_runs WHERE state='running'
ON CONFLICT DO NOTHING;

-- name: RetryAbandonedRun :exec
INSERT INTO refresh_failures(run_id,source_id)
SELECT id,'*' FROM refresh_runs WHERE id=$1 AND space_id=$2 AND state='running'
ON CONFLICT DO NOTHING;
