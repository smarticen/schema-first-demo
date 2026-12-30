CREATE VIEW unsettled_documents AS
WITH RECURSIVE
edges(space_id,child,parent,revision) AS MATERIALIZED (
    SELECT space_id,child,parent,revision FROM case_support_edges
),
waiting(space_id,source_id) AS (
    SELECT space_id,source_id FROM source_obligations
    WHERE document_id=source_id AND attempt='input'
    UNION
    SELECT o.space_id,c.source_id FROM source_obligations o
       JOIN connector_items c ON c.parent_id=o.source_id AND c.external_id=o.document_id
    WHERE c.state='active' AND (o.revision='' OR c.remote_cursor<>o.revision)
    UNION
    SELECT e.space_id,e.child FROM edges e
    LEFT JOIN sources p ON p.id=e.parent AND p.space_id=e.space_id AND p.status=1 AND p.sync_cursor=e.revision
    LEFT JOIN source_metadata m ON m.source_id=p.id AND m.cursor=p.sync_cursor
    WHERE e.parent='' OR m.source_id IS NULL
    UNION
    SELECT e.space_id,e.child FROM edges e
       JOIN waiting w ON w.space_id=e.space_id AND w.source_id=e.parent
)
SELECT space_id,source_id FROM waiting;
