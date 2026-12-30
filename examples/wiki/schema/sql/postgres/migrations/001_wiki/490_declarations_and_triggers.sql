
CREATE VIEW declaration_observations AS
    SELECT source_id,cursor FROM source_versions
    WHERE strpos(content,'ares-facts')>0 AND (strpos(content,'```')>0 OR strpos(content,'~~~')>0);

-- Publication, membership and search invariants

CREATE FUNCTION wiki_fence_new_space() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO publication_fences(space_id) VALUES(new.id) ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fence_new_space AFTER INSERT ON spaces
FOR EACH ROW EXECUTE FUNCTION wiki_fence_new_space();

CREATE FUNCTION wiki_fence_source_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF old.sync_cursor IS DISTINCT FROM new.sync_cursor OR old.status<>new.status THEN
        UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fence_source_change AFTER UPDATE OF sync_cursor,status ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_fence_source_change();

CREATE FUNCTION wiki_fence_saved_document() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.sync_cursor<>'' THEN
        UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fence_saved_document AFTER INSERT ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_fence_saved_document();

CREATE FUNCTION wiki_remember_case_folder() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF old.kind='doc' THEN
        UPDATE case_documents SET deleted_folder=old.parent WHERE item_id=old.id AND space_id=old.space_id;
    END IF;
    RETURN OLD;
END;
$$;
CREATE TRIGGER remember_case_folder BEFORE DELETE ON library_items
FOR EACH ROW EXECUTE FUNCTION wiki_remember_case_folder();

CREATE FUNCTION wiki_fence_obligation_open() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fence_obligation_open AFTER INSERT ON source_obligations
FOR EACH ROW EXECUTE FUNCTION wiki_fence_obligation_open();

CREATE FUNCTION wiki_fence_obligation_done() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=old.space_id;
    RETURN OLD;
END;
$$;
CREATE TRIGGER fence_obligation_done AFTER DELETE ON source_obligations
FOR EACH ROW EXECUTE FUNCTION wiki_fence_obligation_done();

CREATE FUNCTION wiki_fence_pending_source() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.sync_cursor='' THEN
        UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fence_pending_source AFTER INSERT ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_fence_pending_source();

CREATE FUNCTION wiki_fence_parser() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1
    WHERE space_id=(SELECT space_id FROM sources WHERE id=new.source_id);
    RETURN NEW;
END;
$$;
CREATE TRIGGER fence_parser AFTER INSERT ON source_declarations
FOR EACH ROW EXECUTE FUNCTION wiki_fence_parser();

CREATE FUNCTION wiki_protect_update_owner() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM id FROM spaces WHERE id=old.space_id FOR UPDATE;
    IF old.role='owner' AND new.role<>'owner' AND (
        EXISTS(SELECT 1 FROM personal_spaces WHERE space_id=old.space_id AND email=old.email)
        OR NOT EXISTS(SELECT 1 FROM members WHERE space_id=old.space_id AND role='owner' AND email<>old.email)
    ) THEN
        RAISE EXCEPTION 'owner required';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER protect_update_owner BEFORE UPDATE OF role ON members
FOR EACH ROW EXECUTE FUNCTION wiki_protect_update_owner();

CREATE FUNCTION wiki_protect_delete_owner() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM id FROM spaces WHERE id=old.space_id FOR UPDATE;
    IF old.role='owner' AND EXISTS(SELECT 1 FROM spaces WHERE id=old.space_id AND status=1) AND (
        EXISTS(SELECT 1 FROM personal_spaces WHERE space_id=old.space_id AND email=old.email)
        OR NOT EXISTS(SELECT 1 FROM members WHERE space_id=old.space_id AND role='owner' AND email<>old.email)
    ) THEN
        RAISE EXCEPTION 'owner required';
    END IF;
    RETURN OLD;
END;
$$;
CREATE TRIGGER protect_delete_owner BEFORE DELETE ON members
FOR EACH ROW EXECUTE FUNCTION wiki_protect_delete_owner();

CREATE FUNCTION wiki_expire_invitations_role() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF old.role<>new.role THEN
        UPDATE invitations SET accepted=1 WHERE space_id=old.space_id AND (invited_by=old.email OR email=old.email);
        UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=old.space_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER expire_invitations_role AFTER UPDATE OF role ON members
FOR EACH ROW EXECUTE FUNCTION wiki_expire_invitations_role();

CREATE FUNCTION wiki_expire_invitations_exit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE invitations SET accepted=1 WHERE space_id=old.space_id AND (invited_by=old.email OR email=old.email);
    UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=old.space_id;
    RETURN OLD;
END;
$$;
CREATE TRIGGER expire_invitations_exit AFTER DELETE ON members
FOR EACH ROW EXECUTE FUNCTION wiki_expire_invitations_exit();

CREATE FUNCTION wiki_expire_invitations_join() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE invitations SET accepted=1 WHERE space_id=new.space_id AND email=new.email;
    UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=new.space_id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER expire_invitations_join AFTER INSERT ON members
FOR EACH ROW EXECUTE FUNCTION wiki_expire_invitations_join();

CREATE FUNCTION wiki_token_retired() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE publication_fences SET permission_epoch=permission_epoch+1 WHERE space_id=old.space_id;
    RETURN OLD;
END;
$$;
CREATE TRIGGER token_retired AFTER DELETE ON agent_tokens
FOR EACH ROW EXECUTE FUNCTION wiki_token_retired();

CREATE FUNCTION wiki_clear_join_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM accepted_invitations WHERE space_id=old.space_id AND email=old.email;
    RETURN OLD;
END;
$$;
CREATE TRIGGER clear_join_receipt AFTER DELETE ON members
FOR EACH ROW EXECUTE FUNCTION wiki_clear_join_receipt();

CREATE FUNCTION wiki_search_fragment_added() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE search_chunks SET index_stamp=replace(gen_random_uuid()::text,'-','') WHERE id=new.id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER search_fragment_added AFTER INSERT ON search_chunks
FOR EACH ROW EXECUTE FUNCTION wiki_search_fragment_added();

CREATE TRIGGER search_fragment_changed AFTER UPDATE OF payload,cursor,channel,subject,item,visual ON search_chunks
FOR EACH ROW EXECUTE FUNCTION wiki_search_fragment_added();

CREATE FUNCTION wiki_search_vector_added() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE search_chunks SET index_stamp=replace(gen_random_uuid()::text,'-','') WHERE id=new.chunk_id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER search_vector_added AFTER INSERT ON search_embeddings
FOR EACH ROW EXECUTE FUNCTION wiki_search_vector_added();

CREATE TRIGGER search_vector_changed AFTER UPDATE OF model,embedding ON search_embeddings
FOR EACH ROW EXECUTE FUNCTION wiki_search_vector_added();

CREATE FUNCTION wiki_search_vector_removed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE search_chunks SET index_stamp=replace(gen_random_uuid()::text,'-','') WHERE id=old.chunk_id;
    RETURN OLD;
END;
$$;
CREATE TRIGGER search_vector_removed AFTER DELETE ON search_embeddings
FOR EACH ROW EXECUTE FUNCTION wiki_search_vector_removed();

CREATE FUNCTION wiki_search_chunk_epoch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO search_epochs(space_id,token) VALUES(new.space_id,new.index_stamp)
    ON CONFLICT(space_id) DO UPDATE SET token=excluded.token;
    RETURN NEW;
END;
$$;
CREATE TRIGGER search_chunk_epoch AFTER UPDATE OF index_stamp ON search_chunks
FOR EACH ROW EXECUTE FUNCTION wiki_search_chunk_epoch();

CREATE FUNCTION wiki_search_chunk_removed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE search_epochs SET token=replace(gen_random_uuid()::text,'-','') WHERE space_id=old.space_id;
    RETURN OLD;
END;
$$;
CREATE TRIGGER search_chunk_removed AFTER DELETE ON search_chunks
FOR EACH ROW EXECUTE FUNCTION wiki_search_chunk_removed();

CREATE FUNCTION wiki_search_space_status() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.status<>old.status THEN
        UPDATE search_epochs SET token=replace(gen_random_uuid()::text,'-','') WHERE space_id=new.id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER search_space_status AFTER UPDATE OF status ON spaces
FOR EACH ROW EXECUTE FUNCTION wiki_search_space_status();

CREATE FUNCTION wiki_search_source_status() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.status<>old.status OR new.sync_cursor<>old.sync_cursor THEN
        UPDATE search_epochs SET token=replace(gen_random_uuid()::text,'-','') WHERE space_id=new.space_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER search_source_status AFTER UPDATE OF status,sync_cursor ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_search_source_status();

CREATE FUNCTION wiki_search_page_status() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.status<>old.status OR new.archived<>old.archived THEN
        UPDATE search_epochs SET token=replace(gen_random_uuid()::text,'-','') WHERE space_id=new.space_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER search_page_status AFTER UPDATE OF status,archived ON wiki_pages
FOR EACH ROW EXECUTE FUNCTION wiki_search_page_status();

CREATE FUNCTION wiki_obligation_cold_start() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.status=1 AND new.sync_cursor='' THEN
        INSERT INTO source_obligations
        VALUES(new.space_id,new.id,new.id,replace(gen_random_uuid()::text,'-',''),'input','','等待首次同步');
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER obligation_cold_start AFTER INSERT ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_obligation_cold_start();

CREATE FUNCTION wiki_obligation_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.status=1 AND new.sync_cursor=old.sync_cursor AND (
        old.name<>new.name OR old.tags<>new.tags OR old.source_type<>new.source_type OR
        (old.config::jsonb - 'paused')<>(new.config::jsonb - 'paused')
    ) THEN
        INSERT INTO source_obligations
        VALUES(new.space_id,new.id,new.id,replace(gen_random_uuid()::text,'-',''),'input','','来源有更新，等待同步');
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER obligation_changed AFTER UPDATE OF config,name,tags,source_type ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_obligation_changed();

CREATE FUNCTION wiki_expire_paused_job() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF coalesce((old.config::jsonb->>'paused'),'')<>coalesce((new.config::jsonb->>'paused'),'') THEN
        UPDATE publication_fences SET input_generation=input_generation+1 WHERE space_id=new.space_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER expire_paused_job AFTER UPDATE OF config ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_expire_paused_job();

CREATE FUNCTION wiki_settle_observation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.status=1 AND new.sync_cursor<>old.sync_cursor AND EXISTS (
        SELECT 1 FROM source_declarations WHERE source_id=new.id AND cursor=new.sync_cursor
    ) THEN
        DELETE FROM source_obligations
        WHERE space_id=new.space_id AND source_id=new.id AND document_id=new.id AND attempt='input';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER settle_observation AFTER UPDATE OF sync_cursor ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_settle_observation();

CREATE FUNCTION wiki_clear_source_holds() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF old.status=1 AND new.status<>1 THEN
        DELETE FROM source_obligations WHERE space_id=old.space_id AND source_id=old.id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER clear_source_holds AFTER UPDATE OF status ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_clear_source_holds();

-- A projection repair invalidates any pending publication that depended on it.
CREATE FUNCTION wiki_fence_reparse() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1
    WHERE space_id IN (SELECT space_id FROM sources WHERE id IN (old.source_id,new.source_id));
    RETURN NEW;
END;
$$;
CREATE TRIGGER fence_reparse AFTER UPDATE ON source_declarations
FOR EACH ROW EXECUTE FUNCTION wiki_fence_reparse();

CREATE FUNCTION wiki_fence_unparsed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE publication_fences SET input_generation=input_generation+1
    WHERE space_id=(SELECT space_id FROM sources WHERE id=old.source_id);
    RETURN OLD;
END;
$$;
CREATE TRIGGER fence_unparsed AFTER DELETE ON source_declarations
FOR EACH ROW EXECUTE FUNCTION wiki_fence_unparsed();

CREATE FUNCTION wiki_immutable_library_creator() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF old.creator_principal<>new.creator_principal OR old.author<>new.author THEN
        RAISE EXCEPTION 'library creator is immutable';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER immutable_library_creator BEFORE UPDATE OF creator_principal,author ON library_items
FOR EACH ROW EXECUTE FUNCTION wiki_immutable_library_creator();

CREATE FUNCTION wiki_library_grant_join() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO library_member_grants(space_id,email) VALUES(new.space_id,new.email);
    RETURN NEW;
END;
$$;
CREATE TRIGGER library_grant_join AFTER INSERT ON members
FOR EACH ROW EXECUTE FUNCTION wiki_library_grant_join();

CREATE FUNCTION wiki_library_grant_exit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM library_member_grants WHERE space_id=old.space_id AND email=old.email;
    RETURN OLD;
END;
$$;
CREATE TRIGGER library_grant_exit AFTER DELETE ON members
FOR EACH ROW EXECUTE FUNCTION wiki_library_grant_exit();

CREATE FUNCTION wiki_library_grant_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF old.role<>new.role OR old.space_id<>new.space_id OR old.email<>new.email THEN
        DELETE FROM library_member_grants WHERE space_id=old.space_id AND email=old.email;
        INSERT INTO library_member_grants(space_id,email) VALUES(new.space_id,new.email);
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER library_grant_change AFTER UPDATE ON members
FOR EACH ROW EXECUTE FUNCTION wiki_library_grant_change();

CREATE FUNCTION wiki_discard_edited_relation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.properties <> NEW.properties THEN
        DELETE FROM schema_inbound_edits
        WHERE space_id=NEW.space_id AND consumer_schema=NEW.id AND slot_kind='relation'
        AND NOT EXISTS (
        SELECT 1 FROM wiki_elements(NEW.properties) f
        JOIN schema_retirements r ON r.space_id=NEW.space_id
        AND r.schema_id=schema_inbound_edits.source_schema
        WHERE (f.value::jsonb->>'key')=schema_inbound_edits.slot_id
        AND (f.value::jsonb->>'value_type')='relation'
        AND (f.value::jsonb->>'target_type')=r.target_id
        );
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER discard_edited_relation AFTER UPDATE OF properties ON meta_schemas
FOR EACH ROW EXECUTE FUNCTION wiki_discard_edited_relation();

CREATE FUNCTION wiki_finish_inbound_edits() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM schema_inbound_edits WHERE space_id=NEW.space_id AND source_schema=NEW.schema_id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER finish_inbound_edits AFTER INSERT ON retired_types
FOR EACH ROW EXECUTE FUNCTION wiki_finish_inbound_edits();

CREATE FUNCTION wiki_page_observations_added() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO page_observation_index SELECT * FROM published_page_observations WHERE id=new.id ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;
CREATE TRIGGER page_observations_added AFTER INSERT ON wiki_pages
FOR EACH ROW EXECUTE FUNCTION wiki_page_observations_added();

CREATE FUNCTION wiki_page_observations_replaced() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM page_observation_index WHERE id=old.id;
    INSERT INTO page_observation_index SELECT * FROM published_page_observations WHERE id=new.id ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;
CREATE TRIGGER page_observations_replaced AFTER UPDATE OF space_id,source_refs,entries,attribute_facts ON wiki_pages
FOR EACH ROW EXECUTE FUNCTION wiki_page_observations_replaced();

CREATE FUNCTION wiki_page_observations_head() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF new.status<>old.status OR new.sync_cursor<>old.sync_cursor THEN
        UPDATE page_observation_index SET superseded=(new.status<>1 OR cursor<>new.sync_cursor)::int::bigint
        WHERE space_id=new.space_id AND source_id=new.id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER page_observations_head AFTER UPDATE OF status,sync_cursor ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_page_observations_head();

CREATE FUNCTION wiki_page_observations_removed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE page_observation_index SET superseded=1 WHERE space_id=old.space_id AND source_id=old.id;
    RETURN OLD;
END;
$$;
CREATE TRIGGER page_observations_removed AFTER DELETE ON sources
FOR EACH ROW EXECUTE FUNCTION wiki_page_observations_removed();

CREATE FUNCTION wiki_access_index_hold() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE search_epochs SET token=replace(gen_random_uuid()::text,'-','') WHERE space_id=new.space_id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER access_index_hold AFTER INSERT ON source_obligations
FOR EACH ROW EXECUTE FUNCTION wiki_access_index_hold();

CREATE TRIGGER access_index_release AFTER DELETE ON source_obligations
FOR EACH ROW EXECUTE FUNCTION wiki_search_chunk_removed();

CREATE FUNCTION wiki_discard_revoked_proposals() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE case_reviews SET decision='declined',payload='',decided_at=unixepoch()
    WHERE token_id=OLD.id AND decision='pending';
    RETURN OLD;
END;
$$;
CREATE TRIGGER discard_revoked_proposals AFTER DELETE ON agent_tokens
FOR EACH ROW EXECUTE FUNCTION wiki_discard_revoked_proposals();
