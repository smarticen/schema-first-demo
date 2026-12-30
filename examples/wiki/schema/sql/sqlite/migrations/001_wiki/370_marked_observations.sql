
-- Find possible declarations without scanning every body on each read.
-- The parser rechecks the original before accepting a fact or ordinary prose.
CREATE INDEX marked_observations ON source_versions(source_id,cursor)
    WHERE instr(content,'ares-facts')>0 AND (instr(content,'```')>0 OR instr(content,'~~~')>0);
