
CREATE TABLE chunk_visuals (
    chunk_id INTEGER NOT NULL REFERENCES search_chunks(id) ON DELETE CASCADE,
    asset_ref TEXT NOT NULL,
    visual BLOB NOT NULL,
    PRIMARY KEY(chunk_id,asset_ref)
);

-- A re-granted item receives a new local identity and fresh media grants.
