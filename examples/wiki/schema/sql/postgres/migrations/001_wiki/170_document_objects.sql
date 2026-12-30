
-- An object digest identifies bytes within a space. Access requires a live grant.
CREATE TABLE document_objects (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    digest TEXT NOT NULL,
    content BYTEA NOT NULL,
    PRIMARY KEY(space_id,digest)
);
