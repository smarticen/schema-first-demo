
CREATE VIEW access_suspended_documents AS
WITH RECURSIVE blocked(space_id,source_id) AS (
    SELECT o.space_id,c.source_id FROM source_obligations o
    CROSS JOIN connector_items c ON c.parent_id=o.source_id AND c.external_id=o.document_id
    WHERE o.revision='' AND o.attempt GLOB 'access:*' AND c.state='active'
    UNION
    SELECT e.space_id,e.child FROM blocked b
    CROSS JOIN case_support_edges e ON e.space_id=b.space_id AND e.parent=b.source_id
)
SELECT space_id,source_id FROM blocked;

CREATE VIEW published_page_references AS
SELECT w.id,w.space_id,CAST(r.value AS TEXT) AS ref FROM wiki_pages w,json_each(w.source_refs) r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.entries) e,json_each(e.value,'$.evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.entries) e,
    json_each(e.value,'$.support') g,json_each(g.value,'$.required') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.entries) e,
    json_each(e.value,'$.scopes') s,json_each(s.value,'$.context_evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.attribute_facts) f,json_each(f.value,'$.evidence') r;

CREATE VIEW published_page_observations AS
SELECT r.id,r.space_id,substr(r.ref,1,instr(r.ref,'@')-1) AS source_id,
       substr(r.ref,instr(r.ref,'@')+1,instr(r.ref,'#')-instr(r.ref,'@')-1) AS cursor,
       NOT EXISTS (SELECT 1 FROM sources s WHERE s.id=substr(r.ref,1,instr(r.ref,'@')-1)
       AND s.space_id=r.space_id AND s.status=1 AND instr(r.ref,s.id||'@'||s.sync_cursor||'#')=1) AS superseded
FROM published_page_references r WHERE r.ref IS NOT NULL;

CREATE VIEW unavailable_page_observations AS
SELECT id,source_id||'@'||cursor AS version FROM page_observation_index WHERE superseded=1
UNION
SELECT i.id,i.source_id||'@'||i.cursor FROM unsettled_documents u
CROSS JOIN page_observation_index i ON i.space_id=u.space_id AND i.source_id=u.source_id;

CREATE VIEW access_affected_pages AS
SELECT w.space_id,w.id,w.page_key FROM (SELECT DISTINCT id FROM unavailable_page_observations) b
CROSS JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW changed_page_state AS
WITH affected AS (
    SELECT id,json_group_array(version) AS missing FROM unavailable_page_observations GROUP BY id
)
SELECT w.id,w.space_id,w.page_key,b.missing,
    CASE WHEN NOT EXISTS (
        SELECT 1 FROM page_observation_index p WHERE p.id=w.id AND p.superseded=0
          AND p.source_id||'@'||p.cursor NOT IN (SELECT value FROM json_each(b.missing))
    ) THEN '[]' ELSE (
        SELECT json_group_array(json_object('index',e.key,'refs',json_extract(g.value,'$.required')))
        FROM json_each(w.entries) e CROSS JOIN json_each(CASE
           WHEN json_array_length(e.value,'$.support')>0 THEN json_extract(e.value,'$.support')
           WHEN json_array_length(e.value,'$.evidence')=1 THEN json_array(json_object('required',json_extract(e.value,'$.evidence')))
           ELSE '[]' END) g
        WHERE json_array_length(e.value,'$.evidence')>0 AND json_array_length(g.value,'$.required')>0
          AND NOT EXISTS (
             SELECT 1 FROM json_each(g.value,'$.required') r
             WHERE instr(r.value,'#')=0 OR substr(r.value,1,instr(r.value,'#')-1) IN
                 (SELECT value FROM json_each(b.missing))
          )
          AND (coalesce(json_array_length(e.value,'$.scopes'),0)=0 OR EXISTS (
             SELECT 1 FROM json_each(e.value,'$.scopes') s WHERE s.type='object' AND NOT EXISTS (
                 SELECT 1 FROM json_each(s.value,'$.context_evidence') r
                 WHERE instr(r.value,'#')=0 OR substr(r.value,1,instr(r.value,'#')-1) IN
                    (SELECT value FROM json_each(b.missing))
             )
          ))
    ) END AS survivors
FROM affected b CROSS JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW surviving_page_groups AS
SELECT b.id,json_extract(w.entries,'$['||json_extract(g.value,'$.index')||'].id') AS entry_id,
    json_extract(w.entries,'$['||json_extract(g.value,'$.index')||'].text') AS body, json_extract(g.value,'$.refs') AS refs
FROM changed_page_state b CROSS JOIN wiki_pages w ON w.id=b.id CROSS JOIN json_each(b.survivors) g;
