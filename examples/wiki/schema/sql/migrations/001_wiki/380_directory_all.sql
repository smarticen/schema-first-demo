
CREATE INDEX directory_all ON wiki_pages(space_id,status,archived,updated_at,id);

CREATE INDEX directory_topic ON wiki_pages(space_id,status,archived,topic_id);
