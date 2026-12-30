
CREATE TABLE chunk_visuals (
    chunk_id BIGINT NOT NULL REFERENCES search_chunks(id) ON DELETE CASCADE,
    asset_ref TEXT NOT NULL,
    visual BYTEA NOT NULL,
    PRIMARY KEY(chunk_id,asset_ref)
);

-- A re-granted item receives a new local identity and fresh media grants.
