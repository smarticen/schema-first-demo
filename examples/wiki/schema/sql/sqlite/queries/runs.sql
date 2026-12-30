-- name: FinishRefreshRun :execresult
INSERT OR REPLACE INTO refresh_runs
    (id,space_id,phase,state,changed_count,failed_count,error_summary,started_at,finished_at,
     withdrawn_count,publication_count,source_results)
SELECT id,space_id,?,?,changed_count,?,?,started_at,?,withdrawn_count,publication_count,source_results
FROM refresh_runs WHERE refresh_runs.id=? AND refresh_runs.space_id=? AND state='running';

-- name: RecoverRetry :exec
INSERT OR IGNORE INTO refresh_failures(run_id,source_id)
SELECT id,'*' FROM refresh_runs WHERE state='running';

-- name: RetryAbandonedRun :exec
INSERT OR IGNORE INTO refresh_failures(run_id,source_id)
SELECT id,'*' FROM refresh_runs WHERE id=? AND space_id=? AND state='running';
