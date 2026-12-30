
-- Track exact source revisions behind the published page.
CREATE TABLE page_observation_index (
    id TEXT NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE,
    space_id TEXT NOT NULL,
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    superseded INTEGER NOT NULL,
    PRIMARY KEY(id,source_id,cursor)
);

CREATE TABLE media_embeddings (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    model TEXT NOT NULL,
    chunk_id INTEGER NOT NULL,
    asset_ref TEXT NOT NULL,
    embedding BLOB NOT NULL,
    PRIMARY KEY(space_id,model,chunk_id,asset_ref),
    FOREIGN KEY(chunk_id,model) REFERENCES search_embeddings(chunk_id,model) ON DELETE CASCADE
);

CREATE TABLE case_reviews (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    origin TEXT NOT NULL,
    case_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    token_id TEXT NOT NULL,
    payload_digest TEXT NOT NULL,
    payload TEXT NOT NULL,
    decision TEXT NOT NULL DEFAULT 'pending' CHECK(decision IN ('pending','declined','approved')),
    reviewer TEXT NOT NULL DEFAULT '',
    submitted_at INTEGER NOT NULL DEFAULT (unixepoch()),
    decided_at INTEGER NOT NULL DEFAULT 0,
    UNIQUE (space_id, origin, case_id, event_id),
    CHECK ((decision = 'pending') = (payload <> ''))
);
