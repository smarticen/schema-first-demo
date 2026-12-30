
CREATE TABLE file_revisions (
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    space_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    digest TEXT NOT NULL,
    parser TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor),
    FOREIGN KEY(space_id,digest) REFERENCES document_objects(space_id,digest),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);

CREATE TABLE case_grants (
    token_id TEXT PRIMARY KEY NOT NULL REFERENCES agent_tokens(id) ON DELETE CASCADE,
    folder_id TEXT NOT NULL
);

-- Retellings depend on their cited originals and cannot supply independent evidence.
CREATE TABLE case_documents (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    origin TEXT NOT NULL,
    case_id TEXT NOT NULL,
    item_id TEXT NOT NULL UNIQUE,
    deleted_folder TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(space_id,origin,case_id)
);
