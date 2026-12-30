
-- Rebuildable search projections are scoped to the space and their source revision.
CREATE TABLE search_chunks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    channel TEXT NOT NULL CHECK (channel IN ('raw','wiki')),
    subject TEXT NOT NULL,
    item TEXT NOT NULL,
    cursor TEXT NOT NULL,
    payload TEXT NOT NULL,
    visual BLOB,
    index_stamp TEXT NOT NULL DEFAULT '',
    UNIQUE(space_id,channel,subject,item)
);

CREATE VIRTUAL TABLE search_lex USING fts5(title, fragment, tokenize = 'unicode61 remove_diacritics 2');

CREATE TABLE search_embeddings (
    chunk_id INTEGER NOT NULL REFERENCES search_chunks(id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    embedding BLOB NOT NULL,
    PRIMARY KEY(chunk_id,model)
);

CREATE TABLE library_checkpoints (
    item_id TEXT PRIMARY KEY NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL,
    payload BLOB NOT NULL
);

-- Stable section identities survive renaming and retirement.
