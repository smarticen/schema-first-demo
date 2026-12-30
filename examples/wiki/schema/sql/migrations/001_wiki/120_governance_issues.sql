
CREATE TABLE governance_issues (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    kind TEXT NOT NULL,
    page_key TEXT NOT NULL,
    source_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    detail TEXT NOT NULL,
    evidence TEXT NOT NULL
);

-- A citation pins both the body and its metadata at the same source revision.
CREATE TABLE source_metadata (
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    name TEXT NOT NULL,
    source_type TEXT NOT NULL,
    attributes TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);

CREATE TABLE entry_evidence (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    anchor TEXT NOT NULL,
    PRIMARY KEY(space_id,page_key,entry_id,source_id,cursor,anchor),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);
