
CREATE VIEW visible_page_links AS
WITH changed AS MATERIALIZED (SELECT * FROM changed_page_state)
SELECT l.* FROM page_links l
LEFT JOIN changed source ON source.space_id=l.space_id AND source.page_key=l.from_key
LEFT JOIN changed dest ON dest.space_id=l.space_id AND dest.page_key=l.to_key
WHERE (dest.id IS NULL OR dest.survivors<>'[]') AND (source.id IS NULL OR (source.survivors<>'[]' AND (
    (l.kind='relation' AND EXISTS (
        SELECT 1 FROM wiki_pages w
        CROSS JOIN published_schemas p ON p.space_id=w.space_id AND p.schema_id=w.schema_id
        CROSS JOIN json_each(w.attribute_facts) f
        CROSS JOIN json_each(p.definition,'$.properties') d
        CROSS JOIN json_each(CASE WHEN substr(json_extract(f.value,'$.value'),1,1)='['
            THEN json_extract(f.value,'$.value') ELSE json_array(json_extract(f.value,'$.value')) END) v
        WHERE w.id=source.id AND v.value=l.to_key
          AND json_extract(d.value,'$.value_type')='relation'
          AND json_extract(d.value,'$.key')=json_extract(f.value,'$.key')
          AND EXISTS (SELECT 1 FROM json_each(f.value,'$.evidence') r
            WHERE substr(r.value,1,instr(r.value,'#')-1) NOT IN (SELECT value FROM json_each(source.missing)))
    ))
    OR (l.kind='inline' AND EXISTS (
        SELECT 1 FROM wiki_pages w CROSS JOIN json_each(source.survivors) g
        WHERE w.id=source.id AND instr(json_extract(w.entries,'$['||json_extract(g.value,'$.index')||'].text'),'[[wiki:'||l.to_key||'|')>0
    ))
)));
