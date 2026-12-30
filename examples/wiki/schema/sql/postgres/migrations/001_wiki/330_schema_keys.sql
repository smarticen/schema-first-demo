
CREATE UNIQUE INDEX schema_keys ON meta_schemas(space_id, lower(schema_key)) WHERE status=1;
