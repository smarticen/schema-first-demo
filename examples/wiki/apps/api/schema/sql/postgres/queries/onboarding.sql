-- name: LinkStarterSchemas :exec
UPDATE meta_schemas AS target
SET kind=CASE WHEN schema_key='notes' THEN 'record' ELSE 'entity' END,
    properties=(properties::jsonb || jsonb_build_array(
        jsonb_build_object('key','date','label','观察日期','value_type','date'),
        jsonb_build_object('key','related','label','关联观察','value_type','relation','multiple',true,
            'target_type',(SELECT other.id FROM meta_schemas AS other WHERE other.space_id=target.space_id
                AND other.schema_key=CASE WHEN target.schema_key='sky' THEN 'plants' ELSE 'sky' END LIMIT 1))
    ))::text
WHERE target.space_id=$1;
