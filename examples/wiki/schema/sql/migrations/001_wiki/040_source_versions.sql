
CREATE TABLE source_versions (
    source_id TEXT NOT NULL REFERENCES sources(id),
    cursor TEXT NOT NULL,
    content TEXT NOT NULL,
    origin TEXT NOT NULL,
    asset TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor)
);
