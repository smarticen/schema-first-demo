
CREATE INDEX inbound_consumer ON schema_inbound_edits(space_id,consumer_schema,slot_kind);

CREATE INDEX published_runs ON audit_log(space_id,target_id) WHERE action='publish';

CREATE INDEX withdrawn_pages ON page_changes(space_id,run_id) WHERE operation='retract' AND entry_id='';

CREATE INDEX page_observation_source ON page_observation_index(space_id,source_id);

CREATE INDEX page_observation_old ON page_observation_index(id) WHERE superseded=1;

CREATE INDEX media_embedding_parent ON media_embeddings(chunk_id,model);

CREATE INDEX case_inbox ON case_reviews(space_id,id) WHERE decision='pending';

CREATE INDEX writer_inbox ON case_reviews(token_id) WHERE decision='pending';

CREATE UNIQUE INDEX named_receipt ON raw_receipts(source_id,external_id,revision)
    WHERE revision<>'';
