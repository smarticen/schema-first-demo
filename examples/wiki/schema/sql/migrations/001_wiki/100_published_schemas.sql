
CREATE TABLE published_schemas (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_id TEXT NOT NULL REFERENCES meta_schemas(id),
    definition TEXT NOT NULL,
    PRIMARY KEY (space_id, schema_id)
);

CREATE TABLE schema_retirements (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_id TEXT NOT NULL REFERENCES meta_schemas(id),
    strategy TEXT NOT NULL CHECK (strategy IN ('archive','merge','delete')),
    target_id TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (space_id, schema_id)
);

CREATE TABLE page_redirects (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    old_key TEXT NOT NULL,
    new_key TEXT NOT NULL,
    PRIMARY KEY(space_id, old_key)
);

CREATE TABLE page_links (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    from_key TEXT NOT NULL,
    to_key TEXT NOT NULL,
    kind TEXT NOT NULL,
    PRIMARY KEY(space_id, from_key, to_key, kind)
);
