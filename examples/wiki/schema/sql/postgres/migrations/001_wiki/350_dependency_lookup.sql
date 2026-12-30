
CREATE INDEX dependency_lookup ON source_metadata(source_id,cursor)
 WHERE strpos(attributes,'"@upstream"')>0;
