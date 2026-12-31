-- name: PageReviews :many
SELECT page_key,entry_id,fingerprint,decision,reason FROM evidence_reviews WHERE space_id=sqlc.arg('space_id');

-- name: RemoveReviews :exec
DELETE FROM evidence_reviews WHERE space_id=sqlc.arg('space_id') AND page_key=sqlc.arg('page_key');

-- name: InvalidReview :exec
DELETE FROM evidence_reviews WHERE space_id=sqlc.arg('space_id') AND page_key=sqlc.arg('page_key') AND entry_id=sqlc.arg('entry_id');
