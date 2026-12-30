
CREATE TABLE media_grants (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    digest TEXT NOT NULL UNIQUE,
    asset_id TEXT NOT NULL,
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor),
    PRIMARY KEY(space_id,source_id,cursor,asset_id)
);
