
CREATE TABLE publications (
    source_id TEXT PRIMARY KEY NOT NULL REFERENCES sources(id),
    page_id TEXT NOT NULL REFERENCES wiki_pages(id),
    cursor TEXT NOT NULL,
    page_version BIGINT NOT NULL,
    schema_id TEXT NOT NULL,
    schema_version BIGINT NOT NULL
);
