-- SQLite permits NULL in a non-integer PRIMARY KEY unless explicitly constrained.
-- Keep the original table until every row has passed the new constraint.
CREATE TABLE todos_next (
    id TEXT NOT NULL PRIMARY KEY,
    title TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    completed INTEGER NOT NULL DEFAULT 0,
    status INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

INSERT INTO todos_next (id, title, content, completed, status, created_at, updated_at)
SELECT id, title, content, completed, status, created_at, updated_at FROM todos;

DROP TABLE todos;
ALTER TABLE todos_next RENAME TO todos;
CREATE INDEX idx_todos_status ON todos (status);
CREATE INDEX idx_todos_title ON todos (title);
CREATE INDEX idx_todos_updated_at ON todos (updated_at);
CREATE INDEX idx_todos_active_created ON todos (created_at DESC, id) WHERE status = 1;
