-- name: WriterTarget :one
SELECT file FROM pragma_database_list WHERE name='main';

-- name: WriterRelease :one
-- SQLite retains the OS file lock until all writes have drained.
SELECT EXISTS (SELECT 1 FROM pragma_database_list WHERE name='main');
