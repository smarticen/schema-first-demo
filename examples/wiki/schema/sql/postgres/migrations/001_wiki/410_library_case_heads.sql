
-- Evidence, access and delivery

CREATE VIEW library_case_heads AS
    SELECT s.space_id AS space_id,s.id AS source_id,s.sync_cursor AS revision,1 AS registered
    FROM case_documents c
    JOIN sources s ON s.space_id=c.space_id AND s.id=c.item_id AND s.status=1
    UNION ALL
    SELECT s.space_id AS space_id,s.id AS source_id,s.sync_cursor AS revision,0 AS registered
    FROM source_metadata m
    JOIN sources s ON s.id=m.source_id AND s.sync_cursor=m.cursor AND s.status=1
    WHERE (strpos(m.attributes,'"@upstream"')>0 OR strpos(m.attributes,'"@case"')>0)
      AND CASE WHEN (m.attributes IS JSON) THEN
          jsonb_typeof(m.attributes::jsonb->'@upstream') IS NOT NULL OR jsonb_typeof(m.attributes::jsonb->'@case') IS NOT NULL
          ELSE true END
      AND NOT EXISTS(SELECT 1 FROM case_documents c WHERE c.space_id=s.space_id AND c.item_id=s.id);

CREATE VIEW case_support_edges(space_id,child,parent,revision) AS
WITH case_inputs(space_id,source_id,refs) AS (
    SELECT h.space_id AS space_id,h.source_id AS source_id,
       CASE WHEN h.registered=0 OR m.attributes IS NULL OR NOT (m.attributes IS JSON) THEN ''
            WHEN json_extract(m.attributes,'$."@case"')='true'
             AND jsonb_typeof(m.attributes::jsonb->'@upstream')='string'
            THEN json_extract(m.attributes,'$."@upstream"')
            ELSE '' END AS refs
    FROM library_case_heads h
    LEFT JOIN source_metadata m ON m.source_id=h.source_id AND m.cursor=h.revision
)
SELECT c.space_id AS space_id,c.source_id AS child,
       CASE WHEN r.type='string' AND strpos(r.value,'@')>1
              AND strpos(r.value,'#')>strpos(r.value,'@')+1 AND length(trim(substr(r.value,strpos(r.value,'#')+1)))>0
            THEN substr(r.value,1,strpos(r.value,'@')-1) ELSE '' END AS parent,
       substr(r.value,strpos(r.value,'@')+1,greatest(0,strpos(r.value,'#')-strpos(r.value,'@')-1)) AS revision
    FROM case_inputs c, wiki_elements(
       CASE WHEN NOT (c.refs IS JSON) THEN '[null]'
            WHEN jsonb_typeof(c.refs::jsonb)='array' THEN c.refs
            ELSE '[null]' END) r;

-- Unsettled inputs block downstream material even before the next refresh.
