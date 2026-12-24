ALTER TABLE meta_schemas RENAME TO previous_schemas;
CREATE TABLE meta_schemas (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_key TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    properties TEXT NOT NULL DEFAULT '[]',
    blocks TEXT NOT NULL DEFAULT '[]',
    kind TEXT NOT NULL DEFAULT 'entity',
    instance_policy TEXT NOT NULL DEFAULT 'free',
    instance_list TEXT NOT NULL DEFAULT '',
    status INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

INSERT INTO meta_schemas (id,space_id,schema_key,title,version,properties,blocks,status,created_at,updated_at)
SELECT id,space_id,schema_key,title,version,properties,blocks,status,created_at,updated_at FROM previous_schemas;
DROP TABLE previous_schemas;
CREATE INDEX idx_meta_schemas_space_id ON meta_schemas (space_id);
CREATE INDEX idx_meta_schemas_status ON meta_schemas (status);
