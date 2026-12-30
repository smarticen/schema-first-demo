
CREATE TABLE case_events (
    space_id TEXT NOT NULL,
    origin TEXT NOT NULL,
    case_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    payload_digest TEXT NOT NULL,
    cursor TEXT NOT NULL,
    token_id TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
    PRIMARY KEY(space_id,origin,case_id,event_id),
    FOREIGN KEY(space_id,origin,case_id) REFERENCES case_documents(space_id,origin,case_id)
);

CREATE TABLE publication_routes (
    source_id TEXT NOT NULL REFERENCES sources(id),
    route_key TEXT NOT NULL,
    page_id TEXT NOT NULL REFERENCES wiki_pages(id),
    cursor TEXT NOT NULL,
    page_version BIGINT NOT NULL,
    schema_id TEXT NOT NULL,
    schema_version BIGINT NOT NULL,
    PRIMARY KEY(source_id,route_key)
);
