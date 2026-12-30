-- name: UpsertPublication :exec
INSERT OR REPLACE INTO publications(source_id,page_id,cursor,page_version,schema_id,schema_version) VALUES(?,?,?,?,?,?);

-- name: PublishDefinitions :exec
INSERT INTO published_schemas(space_id,schema_id,definition)
SELECT space_id,id,json_object('id',id,'space_id',space_id,'schema_key',schema_key,'title',title,
  'kind',kind,'instance_policy',instance_policy,'instance_list',instance_list,
  'properties',json(properties),'blocks',json(blocks),'version',version,
  'questions',json(questions),'ordered_sets',json(ordered_sets),'coverage_review',coverage_review,
  'hint',hint,'backfill',json(CASE WHEN backfill=1 THEN 'true' ELSE 'false' END))
FROM meta_schemas WHERE meta_schemas.space_id=? AND status=1;

-- name: NewPropertyName :exec
INSERT OR IGNORE INTO property_names(space_id,schema_id,label,property_key) VALUES(?,?,?,?);

-- name: NewSectionName :exec
INSERT OR IGNORE INTO section_names(space_id,schema_id,label,block_key) VALUES(?,?,?,?);

-- name: MarkRetiredKey :exec
INSERT OR IGNORE INTO retired_keys(space_id,schema_id,kind,item_key) VALUES(?,?,?,?);

-- name: MarkRetiredEntry :exec
INSERT OR IGNORE INTO retired_entries(space_id,page_key,entry_id) VALUES(?,?,?);

-- name: ArchiveDefinition :exec
INSERT OR IGNORE INTO retired_types(space_id,schema_id,definition) VALUES(?,?,?);
