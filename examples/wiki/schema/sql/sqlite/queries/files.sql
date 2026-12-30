-- name: StoreObject :exec
INSERT OR IGNORE INTO document_objects(space_id,digest,content) VALUES(?,?,?);

-- name: PublishRoute :exec
INSERT OR REPLACE INTO publication_routes(source_id,route_key,page_id,cursor,page_version,schema_id,schema_version) VALUES(?,?,?,?,?,?,?);
