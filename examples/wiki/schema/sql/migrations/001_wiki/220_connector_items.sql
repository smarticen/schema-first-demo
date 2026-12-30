CREATE TABLE connector_items (
    parent_id TEXT NOT NULL REFERENCES sources(id),
    external_id TEXT NOT NULL,
    source_id TEXT NOT NULL UNIQUE REFERENCES sources(id),
    remote_cursor TEXT NOT NULL,
    container TEXT NOT NULL,
    kind TEXT NOT NULL,
    state TEXT NOT NULL,
    PRIMARY KEY(parent_id,external_id)
);
