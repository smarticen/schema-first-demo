CREATE VIEW deliverable_pages AS
WITH changed AS MATERIALIZED (SELECT id,survivors FROM changed_page_state)
SELECT w.id,w.space_id,w.page_key,w.schema_id,w.status,w.archived,w.updated_at,w.topic_id,
       CASE WHEN c.id IS NOT NULL THEN '部分原件待更新' ELSE w.title END AS title,
       CASE WHEN c.id IS NOT NULL THEN '' ELSE w.summary END AS summary,
       CASE WHEN c.id IS NOT NULL THEN 'pending' ELSE w.quality END AS quality,
       CASE WHEN c.id IS NOT NULL THEN '{}' ELSE w.attributes END AS attributes,
       CASE WHEN c.id IS NOT NULL THEN '{}' ELSE w.comparisons END AS comparisons,
       w.attribute_facts,w.entries
FROM wiki_pages w LEFT JOIN changed c ON c.id=w.id
WHERE c.id IS NULL OR c.survivors<>'[]';
