-- name: UpsertPublication :exec
INSERT INTO publications(source_id,page_id,cursor,page_version,schema_id,schema_version) VALUES($1,$2,$3,$4,$5,$6)
ON CONFLICT (source_id) DO UPDATE SET page_id=excluded.page_id, cursor=excluded.cursor, page_version=excluded.page_version, schema_id=excluded.schema_id, schema_version=excluded.schema_version;

-- name: PublishDefinitions :exec
INSERT INTO published_schemas(space_id,schema_id,definition)
SELECT space_id,id,json_build_object('id',id,'space_id',space_id,'schema_key',schema_key,'title',title,
  'kind',kind,'instance_policy',instance_policy,'instance_list',instance_list,
  'properties',properties::json,'blocks',blocks::json,'version',version,
  'questions',questions::json,'ordered_sets',ordered_sets::json,'coverage_review',coverage_review,
  'hint',hint,'backfill',(backfill=1))::text
FROM meta_schemas WHERE meta_schemas.space_id=$1 AND status=1;

-- name: NewPropertyName :exec
INSERT INTO property_names(space_id,schema_id,label,property_key) VALUES($1,$2,$3,$4)
ON CONFLICT DO NOTHING;

-- name: NewSectionName :exec
INSERT INTO section_names(space_id,schema_id,label,block_key) VALUES($1,$2,$3,$4)
ON CONFLICT DO NOTHING;

-- name: MarkRetiredKey :exec
INSERT INTO retired_keys(space_id,schema_id,kind,item_key) VALUES($1,$2,$3,$4)
ON CONFLICT DO NOTHING;

-- name: MarkRetiredEntry :exec
INSERT INTO retired_entries(space_id,page_key,entry_id) VALUES($1,$2,$3)
ON CONFLICT DO NOTHING;

-- name: ArchiveDefinition :exec
INSERT INTO retired_types(space_id,schema_id,definition) VALUES($1,$2,$3)
ON CONFLICT DO NOTHING;
