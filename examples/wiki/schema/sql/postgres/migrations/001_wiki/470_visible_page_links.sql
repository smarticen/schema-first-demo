
CREATE VIEW visible_page_links AS
WITH changed AS MATERIALIZED (SELECT * FROM changed_page_state)
SELECT l.* FROM page_links l
LEFT JOIN changed source ON source.space_id=l.space_id AND source.page_key=l.from_key
LEFT JOIN changed dest ON dest.space_id=l.space_id AND dest.page_key=l.to_key
WHERE (dest.id IS NULL OR dest.survivors<>'[]') AND (source.id IS NULL OR (source.survivors<>'[]' AND (
    (l.kind='relation' AND EXISTS (
        SELECT 1 FROM wiki_pages w
        JOIN published_schemas p ON p.space_id=w.space_id AND p.schema_id=w.schema_id
        CROSS JOIN wiki_elements(w.attribute_facts) f
        CROSS JOIN wiki_elements(p.definition::jsonb->>'properties') d
        CROSS JOIN wiki_elements(CASE WHEN substr((f.value::jsonb->>'value'),1,1)='['
            THEN (f.value::jsonb->>'value') ELSE jsonb_build_array(f.value::jsonb->>'value')::text END) v
        WHERE w.id=source.id AND v.value=l.to_key
          AND (d.value::jsonb->>'value_type')='relation'
          AND (d.value::jsonb->>'key')=(f.value::jsonb->>'key')
          AND EXISTS (SELECT 1 FROM wiki_elements(f.value::jsonb->>'evidence') r
            WHERE split_part(r.value,'#',1) NOT IN (SELECT value FROM wiki_elements(source.missing)))
    ))
    OR (l.kind='inline' AND EXISTS (
        SELECT 1 FROM wiki_pages w CROSS JOIN wiki_elements(source.survivors) g
        WHERE w.id=source.id AND strpos(json_extract(w.entries,'$['||(g.value::jsonb->>'index')||'].text'),'[[wiki:'||l.to_key||'|')>0
    ))
)));
