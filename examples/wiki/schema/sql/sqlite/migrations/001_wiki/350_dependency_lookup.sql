
CREATE INDEX dependency_lookup ON source_metadata(source_id,cursor)
 WHERE instr(attributes,'"@upstream"')>0;
