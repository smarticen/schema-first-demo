
CREATE VIEW denied_page_links AS
SELECT p.id FROM access_suspended_pages p WHERE p.id IN (
    SELECT i.id FROM access_suspended_documents d
    CROSS JOIN page_observation_index i ON i.space_id=d.space_id AND i.source_id=d.source_id
);

-- Only deliver pages whose evidence and access checks still hold.
