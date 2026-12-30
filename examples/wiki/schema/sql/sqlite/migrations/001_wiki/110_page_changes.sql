
CREATE TABLE page_changes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    run_id TEXT NOT NULL,
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    operation TEXT NOT NULL,
    reason TEXT NOT NULL
);
