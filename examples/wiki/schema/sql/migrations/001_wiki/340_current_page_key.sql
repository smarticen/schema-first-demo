
CREATE UNIQUE INDEX current_page_key ON wiki_pages(space_id,page_key) WHERE status=1;

CREATE UNIQUE INDEX current_identity ON wiki_pages(space_id,schema_id,identity_key)
    WHERE status=1 AND archived=0 AND identity_key<>'';

CREATE INDEX directory_lookup ON wiki_pages(space_id,status,archived,schema_id,updated_at,id);

CREATE INDEX publication_pages ON publications(page_id,source_id);

CREATE INDEX backlinks ON page_links(space_id,to_key,from_key);

CREATE INDEX recent_changes ON page_changes(space_id,id);

CREATE INDEX issue_scope ON governance_issues(space_id,kind,page_key);

CREATE INDEX evidence_by_source ON entry_evidence(space_id,source_id,cursor,anchor);

CREATE INDEX publications_source_revision ON publications(source_id,cursor);

CREATE INDEX publication_targets ON publication_routes(page_id);

CREATE INDEX connector_ownership ON connector_items(parent_id,state);

CREATE INDEX search_sources ON sources(space_id,source_type,status);

CREATE INDEX search_schema ON meta_schemas(space_id,status);

CREATE INDEX version_locators ON source_metadata(source_id,cursor,source_type);

CREATE UNIQUE INDEX one_visible_topic ON wiki_pages(space_id,topic_id)
 WHERE status=1 AND archived=0 AND topic_id<>'';

CREATE UNIQUE INDEX live_topic_identity ON topic_registry(space_id,schema_id,identity_key)
 WHERE retired=0 AND identity_key<>'';

CREATE INDEX search_chunks_by_space ON search_chunks(space_id,id);
