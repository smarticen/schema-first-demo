-- name: StoreObject :exec
INSERT INTO document_objects(space_id,digest,content) VALUES($1,$2,$3)
ON CONFLICT DO NOTHING;

-- name: PublishRoute :exec
INSERT INTO publication_routes(source_id,route_key,page_id,cursor,page_version,schema_id,schema_version) VALUES($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT (source_id,route_key) DO UPDATE SET page_id=excluded.page_id, cursor=excluded.cursor, page_version=excluded.page_version, schema_id=excluded.schema_id, schema_version=excluded.schema_version;
