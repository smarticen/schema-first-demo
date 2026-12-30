
CREATE TABLE evidence_reviews (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    author TEXT NOT NULL,
    reason TEXT NOT NULL,
    decision TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(space_id,page_key,entry_id)
);

-- Validate a candidate against the input, permission epoch and active refresh.
CREATE TABLE publication_fences (
    space_id TEXT PRIMARY KEY NOT NULL REFERENCES spaces(id),
    generation INTEGER NOT NULL DEFAULT 0,
    input_generation INTEGER NOT NULL DEFAULT 0,
    active_run TEXT NOT NULL DEFAULT '',
    published_input INTEGER NOT NULL DEFAULT -1,
    permission_epoch INTEGER NOT NULL DEFAULT 0
);
