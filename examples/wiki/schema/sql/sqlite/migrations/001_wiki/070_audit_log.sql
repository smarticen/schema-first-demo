
CREATE TABLE audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    space_id TEXT NOT NULL,
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    target_id TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- A collaborative draft and its last completed revision have independent lifetimes.
CREATE TABLE library_items (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    parent TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    kind TEXT NOT NULL,
    author TEXT NOT NULL,
    created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_body TEXT NOT NULL DEFAULT '',
    creator_principal TEXT NOT NULL DEFAULT ''
);

CREATE TABLE library_updates (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id TEXT NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    mutation TEXT NOT NULL,
    payload BLOB NOT NULL,
    UNIQUE(item_id,mutation)
);

CREATE TABLE library_presence (
    item_id TEXT NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    client TEXT NOT NULL,
    author TEXT NOT NULL,
    focus TEXT NOT NULL,
    seen INTEGER NOT NULL,
    PRIMARY KEY(item_id,client)
);
