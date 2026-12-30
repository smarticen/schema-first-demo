
CREATE VIEW access_suspended_pages AS
SELECT space_id,id,page_key FROM changed_page_state WHERE survivors='[]';
