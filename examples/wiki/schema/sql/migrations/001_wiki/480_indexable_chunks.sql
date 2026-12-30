
CREATE VIEW indexable_chunks AS
SELECT c.id,c.space_id,c.channel,c.index_stamp,c.payload
FROM search_chunks c JOIN spaces sp ON sp.id=c.space_id AND sp.status=1
WHERE (c.channel='raw' AND c.subject NOT IN (SELECT source_id FROM unsettled_documents) AND EXISTS (
    SELECT 1 FROM sources s WHERE s.id=c.subject AND s.space_id=c.space_id
      AND s.status=1 AND s.sync_cursor=c.cursor
)) OR (c.channel='wiki' AND EXISTS (
    SELECT 1 FROM wiki_pages w WHERE w.space_id=c.space_id AND w.page_key=c.subject
      AND w.status=1 AND w.archived=0 AND w.id NOT IN (SELECT id FROM access_affected_pages)
));

CREATE VIEW active_case_grants AS
    SELECT t.id,t.space_id,t.label,t.scopes,g.folder_id,l.title AS folder
    FROM agent_tokens t JOIN case_grants g ON t.id=g.token_id
    JOIN spaces p ON p.id=t.space_id
    JOIN library_items l ON l.id=g.folder_id AND l.space_id=t.space_id AND l.kind='folder'
    WHERE t.expires>unixepoch() AND p.status=1;
