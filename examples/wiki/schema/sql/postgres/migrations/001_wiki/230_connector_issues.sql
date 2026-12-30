
CREATE TABLE connector_issues (
    parent_id TEXT NOT NULL REFERENCES sources(id),
    external_id TEXT NOT NULL,
    detail TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
    PRIMARY KEY(parent_id,external_id)
);

-- The topic survives page moves. Retired identities remain reserved.
CREATE TABLE topic_registry (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    topic_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    identity_key TEXT NOT NULL,
    page_key TEXT NOT NULL,
    retired BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY(space_id,topic_id)
);

-- The original is immutable. A parsed projection can be checked against it.
