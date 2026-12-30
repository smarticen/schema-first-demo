
CREATE VIEW declaration_observations AS
    SELECT source_id,cursor FROM source_versions INDEXED BY marked_observations
    WHERE instr(content,'ares-facts')>0 AND (instr(content,'```')>0 OR instr(content,'~~~')>0);

-- Publication, membership and search invariants

CREATE TRIGGER drop_fragment AFTER DELETE ON search_chunks BEGIN
    DELETE FROM search_lex WHERE rowid=old.id;
END;

CREATE TRIGGER fence_new_space AFTER INSERT ON spaces BEGIN
  INSERT OR IGNORE INTO publication_fences(space_id) VALUES(new.id);
END;

CREATE TRIGGER fence_source_change AFTER UPDATE OF sync_cursor,status ON sources
WHEN old.sync_cursor IS NOT new.sync_cursor OR old.status<>new.status BEGIN
  UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
END;

CREATE TRIGGER fence_saved_document AFTER INSERT ON sources WHEN new.sync_cursor<>'' BEGIN
  UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
END;

CREATE TRIGGER remember_case_folder BEFORE DELETE ON library_items
WHEN old.kind='doc' BEGIN
    UPDATE case_documents SET deleted_folder=old.parent WHERE item_id=old.id AND space_id=old.space_id;
END;

CREATE TRIGGER fence_obligation_open AFTER INSERT ON source_obligations BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
END;

CREATE TRIGGER fence_obligation_done AFTER DELETE ON source_obligations BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=old.space_id;
END;

CREATE TRIGGER fence_pending_source AFTER INSERT ON sources WHEN new.sync_cursor='' BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
END;

CREATE TRIGGER fence_parser AFTER INSERT ON source_declarations BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1
    WHERE space_id=(SELECT space_id FROM sources WHERE id=new.source_id);
END;

CREATE TRIGGER protect_update_owner BEFORE UPDATE OF role ON members
WHEN old.role='owner' AND new.role<>'owner' AND (
    EXISTS(SELECT 1 FROM personal_spaces WHERE space_id=old.space_id AND email=old.email)
    OR NOT EXISTS(SELECT 1 FROM members WHERE space_id=old.space_id AND role='owner' AND email<>old.email)
) BEGIN
    SELECT RAISE(ABORT,'owner required');
END;

CREATE TRIGGER protect_delete_owner BEFORE DELETE ON members
WHEN old.role='owner' AND EXISTS(SELECT 1 FROM spaces WHERE id=old.space_id AND status=1) AND (
    EXISTS(SELECT 1 FROM personal_spaces WHERE space_id=old.space_id AND email=old.email)
    OR NOT EXISTS(SELECT 1 FROM members WHERE space_id=old.space_id AND role='owner' AND email<>old.email)
) BEGIN
    SELECT RAISE(ABORT,'owner required');
END;

CREATE TRIGGER expire_invitations_role AFTER UPDATE OF role ON members WHEN old.role<>new.role BEGIN
    UPDATE invitations SET accepted=1 WHERE space_id=old.space_id AND (invited_by=old.email OR email=old.email);
    UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=old.space_id;
END;

CREATE TRIGGER expire_invitations_exit AFTER DELETE ON members BEGIN
    UPDATE invitations SET accepted=1 WHERE space_id=old.space_id AND (invited_by=old.email OR email=old.email);
    UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=old.space_id;
END;

CREATE TRIGGER expire_invitations_join AFTER INSERT ON members BEGIN
    UPDATE invitations SET accepted=1 WHERE space_id=new.space_id AND email=new.email;
    UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=new.space_id;
END;

CREATE TRIGGER token_retired AFTER DELETE ON agent_tokens BEGIN
    UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=old.space_id;
END;

CREATE TRIGGER clear_join_receipt AFTER DELETE ON members BEGIN
    DELETE FROM accepted_invitations WHERE space_id=old.space_id AND email=old.email;
END;

CREATE TRIGGER search_fragment_added AFTER INSERT ON search_chunks BEGIN
    UPDATE search_chunks SET index_stamp=lower(hex(randomblob(16))) WHERE id=new.id;
END;

CREATE TRIGGER search_fragment_changed AFTER UPDATE OF payload,cursor,channel,subject,item,visual ON search_chunks BEGIN
    UPDATE search_chunks SET index_stamp=lower(hex(randomblob(16))) WHERE id=new.id;
END;

CREATE TRIGGER search_vector_added AFTER INSERT ON search_embeddings BEGIN
    UPDATE search_chunks SET index_stamp=lower(hex(randomblob(16))) WHERE id=new.chunk_id;
END;

CREATE TRIGGER search_vector_changed AFTER UPDATE OF model,embedding ON search_embeddings BEGIN
    UPDATE search_chunks SET index_stamp=lower(hex(randomblob(16))) WHERE id=new.chunk_id;
END;

CREATE TRIGGER search_vector_removed AFTER DELETE ON search_embeddings BEGIN
    UPDATE search_chunks SET index_stamp=lower(hex(randomblob(16))) WHERE id=old.chunk_id;
END;

CREATE TRIGGER search_chunk_epoch AFTER UPDATE OF index_stamp ON search_chunks BEGIN
    INSERT INTO search_epochs(space_id,token) VALUES(new.space_id,new.index_stamp)
    ON CONFLICT(space_id) DO UPDATE SET token=excluded.token;
END;

CREATE TRIGGER search_chunk_removed AFTER DELETE ON search_chunks BEGIN
    UPDATE search_epochs SET token=lower(hex(randomblob(16))) WHERE space_id=old.space_id;
END;

CREATE TRIGGER search_space_status AFTER UPDATE OF status ON spaces WHEN new.status<>old.status BEGIN
    UPDATE search_epochs SET token=lower(hex(randomblob(16))) WHERE space_id=new.id;
END;

CREATE TRIGGER search_source_status AFTER UPDATE OF status,sync_cursor ON sources
WHEN new.status<>old.status OR new.sync_cursor<>old.sync_cursor BEGIN
    UPDATE search_epochs SET token=lower(hex(randomblob(16))) WHERE space_id=new.space_id;
END;

CREATE TRIGGER search_page_status AFTER UPDATE OF status,archived ON wiki_pages
WHEN new.status<>old.status OR new.archived<>old.archived BEGIN
    UPDATE search_epochs SET token=lower(hex(randomblob(16))) WHERE space_id=new.space_id;
END;

CREATE TRIGGER obligation_cold_start AFTER INSERT ON sources
WHEN new.status=1 AND new.sync_cursor='' BEGIN
    INSERT INTO source_obligations
    VALUES(new.space_id,new.id,new.id,lower(hex(randomblob(16))),'input','','等待首次同步');
END;

CREATE TRIGGER obligation_changed AFTER UPDATE OF config,name,tags,source_type ON sources
WHEN new.status=1 AND new.sync_cursor=old.sync_cursor AND (
    old.name<>new.name OR old.tags<>new.tags OR old.source_type<>new.source_type OR
    json_remove(old.config,'$.paused')<>json_remove(new.config,'$.paused')
) BEGIN
    INSERT INTO source_obligations
    VALUES(new.space_id,new.id,new.id,lower(hex(randomblob(16))),'input','','来源有更新，等待同步');
END;

CREATE TRIGGER expire_paused_job AFTER UPDATE OF config ON sources
WHEN coalesce(json_extract(old.config,'$.paused'),'')<>coalesce(json_extract(new.config,'$.paused'),'') BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
END;

CREATE TRIGGER settle_observation AFTER UPDATE OF sync_cursor ON sources
WHEN new.status=1 AND new.sync_cursor<>old.sync_cursor AND EXISTS (
    SELECT 1 FROM source_declarations WHERE source_id=new.id AND cursor=new.sync_cursor
) BEGIN
    DELETE FROM source_obligations
      WHERE space_id=new.space_id AND source_id=new.id AND document_id=new.id AND attempt='input';
END;

CREATE TRIGGER clear_source_holds AFTER UPDATE OF status ON sources
WHEN old.status=1 AND new.status<>1 BEGIN
    DELETE FROM source_obligations WHERE space_id=old.space_id AND source_id=old.id;
END;

-- A projection repair invalidates any pending publication that depended on it.
CREATE TRIGGER fence_reparse AFTER UPDATE ON source_declarations BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1
    WHERE space_id IN (SELECT space_id FROM sources WHERE id IN (old.source_id,new.source_id));
END;

CREATE TRIGGER fence_unparsed AFTER DELETE ON source_declarations BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1
    WHERE space_id=(SELECT space_id FROM sources WHERE id=old.source_id);
END;

CREATE TRIGGER immutable_library_creator BEFORE UPDATE OF creator_principal,author ON library_items
WHEN old.creator_principal<>new.creator_principal OR old.author<>new.author BEGIN
    SELECT RAISE(ABORT,'library creator is immutable');
END;

CREATE TRIGGER library_grant_join AFTER INSERT ON members BEGIN
    INSERT INTO library_member_grants(space_id,email) VALUES(new.space_id,new.email);
END;

CREATE TRIGGER library_grant_exit AFTER DELETE ON members BEGIN
    DELETE FROM library_member_grants WHERE space_id=old.space_id AND email=old.email;
END;

CREATE TRIGGER library_grant_change AFTER UPDATE ON members
WHEN old.role<>new.role OR old.space_id<>new.space_id OR old.email<>new.email BEGIN
    DELETE FROM library_member_grants WHERE space_id=old.space_id AND email=old.email;
    INSERT INTO library_member_grants(space_id,email) VALUES(new.space_id,new.email);
END;

CREATE TRIGGER discard_edited_relation AFTER UPDATE OF properties ON meta_schemas
WHEN OLD.properties <> NEW.properties BEGIN
    DELETE FROM schema_inbound_edits
    WHERE space_id=NEW.space_id AND consumer_schema=NEW.id AND slot_kind='relation'
      AND NOT EXISTS (
          SELECT 1 FROM json_each(NEW.properties) f
          JOIN schema_retirements r ON r.space_id=NEW.space_id
              AND r.schema_id=schema_inbound_edits.source_schema
          WHERE json_extract(f.value,'$.key')=schema_inbound_edits.slot_id
            AND json_extract(f.value,'$.value_type')='relation'
            AND json_extract(f.value,'$.target_type')=r.target_id
      );
END;

CREATE TRIGGER finish_inbound_edits AFTER INSERT ON retired_types BEGIN
    DELETE FROM schema_inbound_edits WHERE space_id=NEW.space_id AND source_schema=NEW.schema_id;
END;

CREATE TRIGGER page_observations_added AFTER INSERT ON wiki_pages BEGIN
    INSERT OR IGNORE INTO page_observation_index SELECT * FROM published_page_observations WHERE id=new.id;
END;

CREATE TRIGGER page_observations_replaced AFTER UPDATE OF space_id,source_refs,entries,attribute_facts ON wiki_pages BEGIN
    DELETE FROM page_observation_index WHERE id=old.id;
    INSERT OR IGNORE INTO page_observation_index SELECT * FROM published_page_observations WHERE id=new.id;
END;

CREATE TRIGGER page_observations_head AFTER UPDATE OF status,sync_cursor ON sources
WHEN new.status<>old.status OR new.sync_cursor<>old.sync_cursor BEGIN
    UPDATE page_observation_index SET superseded=(new.status<>1 OR cursor<>new.sync_cursor)
      WHERE space_id=new.space_id AND source_id=new.id;
END;

CREATE TRIGGER page_observations_removed AFTER DELETE ON sources BEGIN
    UPDATE page_observation_index SET superseded=1 WHERE space_id=old.space_id AND source_id=old.id;
END;

CREATE TRIGGER access_index_hold AFTER INSERT ON source_obligations BEGIN
    UPDATE search_epochs SET token=lower(hex(randomblob(16))) WHERE space_id=new.space_id;
END;

CREATE TRIGGER access_index_release AFTER DELETE ON source_obligations BEGIN
    UPDATE search_epochs SET token=lower(hex(randomblob(16))) WHERE space_id=old.space_id;
END;

CREATE TRIGGER discard_revoked_proposals AFTER DELETE ON agent_tokens
BEGIN
    UPDATE case_reviews SET decision='declined',payload='',decided_at=unixepoch()
    WHERE token_id=OLD.id AND decision='pending';
END;
