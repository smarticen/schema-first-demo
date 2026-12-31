-- name: WriterTarget :one
-- A session-level lock is scoped to this database. Hold it on a dedicated connection.
SELECT current_database()::text AS file WHERE pg_try_advisory_lock(1936093291, 1);

-- name: WriterRelease :one
SELECT pg_advisory_unlock(1936093291, 1) AS released;
