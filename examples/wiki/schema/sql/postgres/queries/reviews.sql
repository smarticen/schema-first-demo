-- name: WriteReview :exec
INSERT INTO evidence_reviews(space_id,page_key,entry_id,fingerprint,decision,reason,author) VALUES($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT(space_id,page_key,entry_id) DO UPDATE SET fingerprint=excluded.fingerprint,decision=excluded.decision,
reason=excluded.reason,author=excluded.author,updated_at=to_char(statement_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS');

-- name: WithdrawMedia :one
SELECT coalesce(sum(CASE WHEN v.asset<>'' THEN 1 ELSE 0 END),0) +
  coalesce(sum(jsonb_array_length(coalesce(json_extract(m.attributes,'$."@media"'),'[]')::jsonb)),0)
FROM source_versions v JOIN source_metadata m ON m.source_id=v.source_id AND m.cursor=v.cursor WHERE v.source_id=$1;
