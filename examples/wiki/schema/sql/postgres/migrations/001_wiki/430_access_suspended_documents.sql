
CREATE VIEW access_suspended_documents AS
WITH RECURSIVE blocked(space_id,source_id) AS (
    SELECT o.space_id,c.source_id FROM source_obligations o
    JOIN connector_items c ON c.parent_id=o.source_id AND c.external_id=o.document_id
    WHERE o.revision='' AND o.attempt LIKE 'access:%' AND c.state='active'
    UNION
    SELECT e.space_id,e.child FROM blocked b
    JOIN case_support_edges e ON e.space_id=b.space_id AND e.parent=b.source_id
)
SELECT space_id,source_id FROM blocked;

CREATE VIEW published_page_references AS
SELECT w.id,w.space_id,CAST(r.value AS TEXT) AS ref FROM wiki_pages w,wiki_elements(w.source_refs) r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.entries) e,wiki_elements(e.value::jsonb->>'evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.entries) e,
    wiki_elements(e.value::jsonb->>'support') g,wiki_elements(g.value::jsonb->>'required') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.entries) e,
    wiki_elements(e.value::jsonb->>'scopes') s,wiki_elements(s.value::jsonb->>'context_evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.attribute_facts) f,wiki_elements(f.value::jsonb->>'evidence') r;

CREATE VIEW published_page_observations AS
SELECT r.id,r.space_id,split_part(r.ref,'@',1) AS source_id,
       split_part(split_part(r.ref,'@',2),'#',1) AS cursor,
       (NOT EXISTS (SELECT 1 FROM sources s WHERE s.id=split_part(r.ref,'@',1)
       AND s.space_id=r.space_id AND s.status=1 AND strpos(r.ref,s.id||'@'||s.sync_cursor||'#')=1))::int::bigint AS superseded
FROM published_page_references r WHERE r.ref IS NOT NULL;

CREATE VIEW unavailable_page_observations AS
SELECT id,source_id||'@'||cursor AS version FROM page_observation_index WHERE superseded=1
UNION
SELECT i.id,i.source_id||'@'||i.cursor FROM unsettled_documents u
JOIN page_observation_index i ON i.space_id=u.space_id AND i.source_id=u.source_id;

CREATE VIEW access_affected_pages AS
SELECT w.space_id,w.id,w.page_key FROM (SELECT DISTINCT id FROM unavailable_page_observations) b
JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW changed_page_state AS
WITH affected AS (
    SELECT id,jsonb_agg(version)::text AS missing FROM unavailable_page_observations GROUP BY id
)
SELECT w.id,w.space_id,w.page_key,b.missing,
    CASE WHEN NOT EXISTS (
        SELECT 1 FROM page_observation_index p WHERE p.id=w.id AND p.superseded=0
          AND p.source_id||'@'||p.cursor NOT IN (SELECT value FROM wiki_elements(b.missing))
    ) THEN '[]' ELSE (
        SELECT coalesce(jsonb_agg(jsonb_build_object('index',e.key,'refs',g.value::jsonb->'required')), '[]'::jsonb)::text
        FROM wiki_elements(w.entries) e CROSS JOIN wiki_elements(CASE
           WHEN jsonb_array_length(e.value::jsonb->'support')>0 THEN (e.value::jsonb->>'support')
           WHEN jsonb_array_length(e.value::jsonb->'evidence')=1 THEN jsonb_build_array(jsonb_build_object('required',e.value::jsonb->'evidence'))::text
           ELSE '[]' END) g
        WHERE jsonb_array_length(e.value::jsonb->'evidence')>0 AND jsonb_array_length(g.value::jsonb->'required')>0
          AND NOT EXISTS (
             SELECT 1 FROM wiki_elements(g.value::jsonb->>'required') r
             WHERE strpos(r.value,'#')=0 OR split_part(r.value,'#',1) IN
                 (SELECT value FROM wiki_elements(b.missing))
          )
          AND (coalesce(jsonb_array_length(e.value::jsonb->'scopes'),0)=0 OR EXISTS (
             SELECT 1 FROM wiki_elements(e.value::jsonb->>'scopes') s WHERE s.type='object' AND NOT EXISTS (
                 SELECT 1 FROM wiki_elements(s.value::jsonb->>'context_evidence') r
                 WHERE strpos(r.value,'#')=0 OR split_part(r.value,'#',1) IN
                    (SELECT value FROM wiki_elements(b.missing))
             )
          ))
    ) END AS survivors
FROM affected b JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW surviving_page_groups AS
SELECT b.id,json_extract(w.entries,'$['||(g.value::jsonb->>'index')||'].id') AS entry_id,
    json_extract(w.entries,'$['||(g.value::jsonb->>'index')||'].text') AS body, (g.value::jsonb->>'refs') AS refs
FROM changed_page_state b JOIN wiki_pages w ON w.id=b.id CROSS JOIN wiki_elements(b.survivors) g;
