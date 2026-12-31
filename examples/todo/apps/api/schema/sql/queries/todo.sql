-- name: GetTodoByID :one
SELECT id, title, content, completed, status, created_at, updated_at
FROM todos
WHERE id = ? AND status = 1
LIMIT 1;

-- name: CreateTodo :exec
INSERT INTO todos (id, title, content, completed, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: UpdateTodo :execrows
UPDATE todos
SET title = ?,
    content = ?,
    completed = ?,
    updated_at = ?
WHERE id = ? AND status = 1;

-- name: SoftDeleteTodo :execrows
UPDATE todos
SET status = 2,
    updated_at = ?
WHERE id = ? AND status = 1;
