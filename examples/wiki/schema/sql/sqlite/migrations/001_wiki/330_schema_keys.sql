
CREATE UNIQUE INDEX schema_keys ON meta_schemas(space_id, schema_key COLLATE NOCASE) WHERE status=1;
