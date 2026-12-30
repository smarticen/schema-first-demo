CREATE TABLE source_declarations (
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    parser TEXT NOT NULL,
    payload TEXT NOT NULL,
    issue TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor,parser),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);

CREATE TABLE published_evidence (
    space_id TEXT PRIMARY KEY NOT NULL REFERENCES spaces(id),
    payload TEXT NOT NULL
);

CREATE TABLE source_obligations (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    source_id TEXT NOT NULL,
    document_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    attempt TEXT NOT NULL,
    topic_id TEXT NOT NULL,
    detail TEXT NOT NULL,
    PRIMARY KEY(space_id,source_id,document_id,revision,attempt,topic_id)
);
