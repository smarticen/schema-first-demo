
-- Find possible declarations without scanning every body on each read.
-- The parser rechecks the original before accepting a fact or ordinary prose.
CREATE INDEX marked_observations ON source_versions(source_id,cursor)
    WHERE strpos(content,'ares-facts')>0 AND (strpos(content,'```')>0 OR strpos(content,'~~~')>0);
