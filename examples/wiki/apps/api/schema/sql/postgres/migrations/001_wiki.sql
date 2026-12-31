-- PostgreSQL 17. All application data, lexical terms and embeddings are local.
CREATE FUNCTION unixepoch() RETURNS bigint
LANGUAGE sql STABLE PARALLEL SAFE AS $$
    SELECT floor(extract(epoch FROM statement_timestamp()))::bigint
$$;

CREATE FUNCTION julianday(value text) RETURNS double precision
LANGUAGE sql STABLE STRICT PARALLEL SAFE AS $$
    SELECT extract(epoch FROM NULLIF(value,'')::timestamptz)::double precision / 86400 + 2440587.5
$$;

-- JSON fields are stored as text to preserve the application's wire representation.
CREATE FUNCTION json_extract(document text, path text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT CASE v WHEN 'true'::jsonb THEN '1' WHEN 'false'::jsonb THEN '0' ELSE v #>> '{}' END
    FROM (SELECT jsonb_path_query_first(document::jsonb, path::jsonpath) AS v) AS extracted
$$;

CREATE FUNCTION wiki_elements(document text) RETURNS TABLE(key bigint, type text, value text)
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE ROWS 4 AS $$
    SELECT n-1, jsonb_typeof(item), item #>> '{}'
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(document::jsonb)='array'
        THEN document::jsonb ELSE '[]'::jsonb END) WITH ORDINALITY AS items(item,n)
$$;

-- The application supplies quoted, pre-tokenized terms. Only the final
-- asterisk on a token is a prefix marker. Operators inside quotes are words.
CREATE FUNCTION wiki_lex_query(expression text) RETURNS tsquery
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT to_tsquery('simple', string_agg(
        quote_literal(parts[1]) || CASE WHEN parts[2]='*' THEN ':*' ELSE '' END,
        CASE WHEN strpos(expression,'" AND "')>0 THEN ' & ' ELSE ' | ' END ORDER BY n))
    FROM regexp_matches(expression, '"([^"]+)"([*]?)', 'g') WITH ORDINALITY AS t(parts,n)
$$;

-- Workspace, original documents, knowledge governance and retrieval

CREATE TABLE spaces (
    id TEXT NOT NULL PRIMARY KEY,
    slug TEXT NOT NULL DEFAULT '' UNIQUE,
    name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    refresh_schedule TEXT NOT NULL DEFAULT 'manual',
    version BIGINT NOT NULL DEFAULT 1,
    status BIGINT NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE sources (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    name TEXT NOT NULL DEFAULT '',
    source_type TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '[]',
    config TEXT NOT NULL DEFAULT '{}',
    sync_cursor TEXT NOT NULL DEFAULT '',
    status BIGINT NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE wiki_pages (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    page_key TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    markdown_body TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    source_refs TEXT NOT NULL DEFAULT '[]',
    status BIGINT NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    schema_id TEXT NOT NULL DEFAULT '',
    attributes TEXT NOT NULL DEFAULT '{}',
    entries TEXT NOT NULL DEFAULT '[]',
    archived BIGINT NOT NULL DEFAULT 0,
    identity_key TEXT NOT NULL DEFAULT '',
    quality TEXT NOT NULL DEFAULT '',
    comparisons TEXT NOT NULL DEFAULT '{}',
    attribute_facts TEXT NOT NULL DEFAULT '[]',
    topic_id TEXT NOT NULL DEFAULT ''
);

CREATE TABLE refresh_runs (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    phase TEXT NOT NULL DEFAULT 'sync',
    state TEXT NOT NULL DEFAULT 'running',
    changed_count BIGINT NOT NULL DEFAULT 0,
    failed_count BIGINT NOT NULL DEFAULT 0,
    error_summary TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL,
    finished_at TEXT NOT NULL DEFAULT '',
    withdrawn_count BIGINT NOT NULL DEFAULT 0,
    publication_count BIGINT NOT NULL DEFAULT 0,
    source_results TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE invitations (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    email TEXT NOT NULL,
    role TEXT NOT NULL,
    digest TEXT NOT NULL UNIQUE,
    expires BIGINT NOT NULL,
    accepted BIGINT NOT NULL DEFAULT 0,
    invited_by TEXT NOT NULL DEFAULT ''
);

CREATE TABLE members (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    email TEXT NOT NULL,
    role TEXT NOT NULL,
    PRIMARY KEY(space_id,email)
);

CREATE TABLE agent_tokens (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    label TEXT NOT NULL,
    scopes TEXT NOT NULL,
    digest TEXT UNIQUE NOT NULL,
    expires BIGINT NOT NULL
);

CREATE TABLE source_versions (
    source_id TEXT NOT NULL REFERENCES sources(id),
    cursor TEXT NOT NULL,
    content TEXT NOT NULL,
    origin TEXT NOT NULL,
    asset TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor)
);

CREATE TABLE publications (
    source_id TEXT PRIMARY KEY NOT NULL REFERENCES sources(id),
    page_id TEXT NOT NULL REFERENCES wiki_pages(id),
    cursor TEXT NOT NULL,
    page_version BIGINT NOT NULL,
    schema_id TEXT NOT NULL,
    schema_version BIGINT NOT NULL
);

CREATE TABLE refresh_failures (
    run_id TEXT NOT NULL REFERENCES refresh_runs(id),
    source_id TEXT NOT NULL,
    PRIMARY KEY(run_id,source_id)
);

CREATE TABLE audit_log (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    space_id TEXT NOT NULL,
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    target_id TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS')
);

-- A collaborative draft and its last completed revision have independent lifetimes.
CREATE TABLE library_items (
    rowid BIGINT GENERATED ALWAYS AS IDENTITY,
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    parent TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    kind TEXT NOT NULL,
    author TEXT NOT NULL,
    created TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
    updated TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
    completed_body TEXT NOT NULL DEFAULT '',
    creator_principal TEXT NOT NULL DEFAULT ''
);

CREATE TABLE library_updates (
    seq BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    item_id TEXT NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    mutation TEXT NOT NULL,
    payload BYTEA NOT NULL,
    UNIQUE(item_id,mutation)
);

CREATE TABLE library_presence (
    item_id TEXT NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    client TEXT NOT NULL,
    author TEXT NOT NULL,
    focus TEXT NOT NULL,
    seen BIGINT NOT NULL,
    PRIMARY KEY(item_id,client)
);

CREATE TABLE accounts (
    email TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    verifier TEXT NOT NULL
);

CREATE TABLE sessions (
    digest TEXT PRIMARY KEY NOT NULL,
    email TEXT NOT NULL REFERENCES accounts(email),
    expires BIGINT NOT NULL
);

CREATE TABLE email_actions (
    email TEXT NOT NULL REFERENCES accounts(email),
    purpose TEXT NOT NULL,
    digest TEXT NOT NULL UNIQUE,
    expires BIGINT NOT NULL,
    PRIMARY KEY(email,purpose)
);

-- This is the editable target. A refresh publishes a frozen definition atomically.
CREATE TABLE meta_schemas (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_key TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    properties TEXT NOT NULL DEFAULT '[]',
    blocks TEXT NOT NULL DEFAULT '[]',
    kind TEXT NOT NULL DEFAULT 'entity',
    instance_policy TEXT NOT NULL DEFAULT 'free',
    instance_list TEXT NOT NULL DEFAULT '',
    status BIGINT NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    hint TEXT NOT NULL DEFAULT '',
    backfill BIGINT NOT NULL DEFAULT 0,
    questions TEXT NOT NULL DEFAULT '[]',
    ordered_sets TEXT NOT NULL DEFAULT '[]',
    coverage_review TEXT NOT NULL DEFAULT ''
);

CREATE TABLE published_schemas (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_id TEXT NOT NULL REFERENCES meta_schemas(id),
    definition TEXT NOT NULL,
    PRIMARY KEY (space_id, schema_id)
);

CREATE TABLE schema_retirements (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_id TEXT NOT NULL REFERENCES meta_schemas(id),
    strategy TEXT NOT NULL CHECK (strategy IN ('archive','merge','delete')),
    target_id TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (space_id, schema_id)
);

CREATE TABLE page_redirects (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    old_key TEXT NOT NULL,
    new_key TEXT NOT NULL,
    PRIMARY KEY(space_id, old_key)
);

CREATE TABLE page_links (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    from_key TEXT NOT NULL,
    to_key TEXT NOT NULL,
    kind TEXT NOT NULL,
    PRIMARY KEY(space_id, from_key, to_key, kind)
);

CREATE TABLE page_changes (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    run_id TEXT NOT NULL,
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    operation TEXT NOT NULL,
    reason TEXT NOT NULL
);

CREATE TABLE governance_issues (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    kind TEXT NOT NULL,
    page_key TEXT NOT NULL,
    source_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    detail TEXT NOT NULL,
    evidence TEXT NOT NULL
);

-- A citation pins both the body and its metadata at the same source revision.
CREATE TABLE source_metadata (
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    name TEXT NOT NULL,
    source_type TEXT NOT NULL,
    attributes TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);

CREATE TABLE entry_evidence (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    anchor TEXT NOT NULL,
    PRIMARY KEY(space_id,page_key,entry_id,source_id,cursor,anchor),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);

-- Rebuildable search projections are scoped to the space and their source revision.
CREATE TABLE search_chunks (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    channel TEXT NOT NULL CHECK (channel IN ('raw','wiki')),
    subject TEXT NOT NULL,
    item TEXT NOT NULL,
    cursor TEXT NOT NULL,
    payload TEXT NOT NULL,
    visual BYTEA,
    index_stamp TEXT NOT NULL DEFAULT '',
    UNIQUE(space_id,channel,subject,item)
);

CREATE TABLE search_lex (
    rowid BIGINT PRIMARY KEY REFERENCES search_chunks(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    fragment TEXT NOT NULL
);
CREATE INDEX search_lex_terms ON search_lex USING gin(to_tsvector('simple',title || ' ' || fragment));

CREATE TABLE search_embeddings (
    chunk_id BIGINT NOT NULL REFERENCES search_chunks(id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    embedding BYTEA NOT NULL,
    PRIMARY KEY(chunk_id,model)
);

CREATE TABLE library_checkpoints (
    item_id TEXT PRIMARY KEY NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    seq BIGINT NOT NULL,
    payload BYTEA NOT NULL
);

-- Stable section identities survive renaming and retirement.
CREATE TABLE section_names (
    space_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    label TEXT NOT NULL,
    block_key TEXT NOT NULL,
    PRIMARY KEY(space_id,schema_id,label)
);

CREATE TABLE retired_keys (
    space_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    PRIMARY KEY(space_id,schema_id,kind,item_key)
);

CREATE TABLE retired_entries (
    space_id TEXT NOT NULL,
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    PRIMARY KEY(space_id,page_key,entry_id)
);

CREATE TABLE evidence_reviews (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    author TEXT NOT NULL,
    reason TEXT NOT NULL,
    decision TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
    PRIMARY KEY(space_id,page_key,entry_id)
);

-- Validate a candidate against the input, permission epoch and active refresh.
CREATE TABLE publication_fences (
    space_id TEXT PRIMARY KEY NOT NULL REFERENCES spaces(id),
    generation BIGINT NOT NULL DEFAULT 0,
    input_generation BIGINT NOT NULL DEFAULT 0,
    active_run TEXT NOT NULL DEFAULT '',
    published_input BIGINT NOT NULL DEFAULT -1,
    permission_epoch BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE retired_types (
    space_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    definition TEXT NOT NULL,
    PRIMARY KEY(space_id,schema_id)
);

CREATE TABLE personal_spaces (
    email TEXT PRIMARY KEY NOT NULL REFERENCES accounts(email),
    space_id TEXT UNIQUE NOT NULL REFERENCES spaces(id)
);

-- An object digest identifies bytes within a space. Access requires a live grant.
CREATE TABLE document_objects (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    digest TEXT NOT NULL,
    content BYTEA NOT NULL,
    PRIMARY KEY(space_id,digest)
);

CREATE TABLE file_revisions (
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    space_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    digest TEXT NOT NULL,
    parser TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor),
    FOREIGN KEY(space_id,digest) REFERENCES document_objects(space_id,digest),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);

CREATE TABLE case_grants (
    token_id TEXT PRIMARY KEY NOT NULL REFERENCES agent_tokens(id) ON DELETE CASCADE,
    folder_id TEXT NOT NULL
);

-- Retellings depend on their cited originals and cannot supply independent evidence.
CREATE TABLE case_documents (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    origin TEXT NOT NULL,
    case_id TEXT NOT NULL,
    item_id TEXT NOT NULL UNIQUE,
    deleted_folder TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(space_id,origin,case_id)
);

CREATE TABLE case_events (
    space_id TEXT NOT NULL,
    origin TEXT NOT NULL,
    case_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    payload_digest TEXT NOT NULL,
    cursor TEXT NOT NULL,
    token_id TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
    PRIMARY KEY(space_id,origin,case_id,event_id),
    FOREIGN KEY(space_id,origin,case_id) REFERENCES case_documents(space_id,origin,case_id)
);

CREATE TABLE publication_routes (
    source_id TEXT NOT NULL REFERENCES sources(id),
    route_key TEXT NOT NULL,
    page_id TEXT NOT NULL REFERENCES wiki_pages(id),
    cursor TEXT NOT NULL,
    page_version BIGINT NOT NULL,
    schema_id TEXT NOT NULL,
    schema_version BIGINT NOT NULL,
    PRIMARY KEY(source_id,route_key)
);

CREATE TABLE media_grants (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    digest TEXT NOT NULL UNIQUE,
    asset_id TEXT NOT NULL,
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor),
    PRIMARY KEY(space_id,source_id,cursor,asset_id)
);

CREATE TABLE chunk_visuals (
    chunk_id BIGINT NOT NULL REFERENCES search_chunks(id) ON DELETE CASCADE,
    asset_ref TEXT NOT NULL,
    visual BYTEA NOT NULL,
    PRIMARY KEY(chunk_id,asset_ref)
);

-- A re-granted item receives a new local identity and fresh media grants.
CREATE TABLE connector_items (
    parent_id TEXT NOT NULL REFERENCES sources(id),
    external_id TEXT NOT NULL,
    source_id TEXT NOT NULL UNIQUE REFERENCES sources(id),
    remote_cursor TEXT NOT NULL,
    container TEXT NOT NULL,
    kind TEXT NOT NULL,
    state TEXT NOT NULL,
    PRIMARY KEY(parent_id,external_id)
);

CREATE TABLE connector_issues (
    parent_id TEXT NOT NULL REFERENCES sources(id),
    external_id TEXT NOT NULL,
    detail TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT to_char(statement_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS'),
    PRIMARY KEY(parent_id,external_id)
);

-- The topic survives page moves. Retired identities remain reserved.
CREATE TABLE topic_registry (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    topic_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    identity_key TEXT NOT NULL,
    page_key TEXT NOT NULL,
    retired BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY(space_id,topic_id)
);

-- The original is immutable. A parsed projection can be checked against it.
CREATE TABLE source_declarations (
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    parser TEXT NOT NULL,
    payload TEXT NOT NULL,
    issue TEXT NOT NULL,
    PRIMARY KEY(source_id,cursor,parser),
    FOREIGN KEY(source_id,cursor) REFERENCES source_versions(source_id,cursor)
);

CREATE TABLE published_evidence (
    space_id TEXT PRIMARY KEY NOT NULL REFERENCES spaces(id),
    payload TEXT NOT NULL
);

CREATE TABLE source_obligations (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    source_id TEXT NOT NULL,
    document_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    attempt TEXT NOT NULL,
    topic_id TEXT NOT NULL,
    detail TEXT NOT NULL,
    PRIMARY KEY(space_id,source_id,document_id,revision,attempt,topic_id)
);

CREATE TABLE observed_heads (
    source_id TEXT NOT NULL,
    external_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    original_digest TEXT NOT NULL,
    ordinal BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY(source_id,external_id,revision)
);

CREATE TABLE accepted_invitations (
    invitation_id TEXT PRIMARY KEY NOT NULL REFERENCES invitations(id),
    space_id TEXT NOT NULL,
    email TEXT NOT NULL
);

CREATE TABLE search_epochs (
    space_id TEXT PRIMARY KEY NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    token TEXT NOT NULL
);

CREATE TABLE library_member_grants (
    id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    space_id TEXT NOT NULL,
    email TEXT NOT NULL,
    UNIQUE(space_id,email)
);

-- The remote revision is opaque. Keep the parser identity in a separate column.
CREATE TABLE observed_parses (
    source_id TEXT NOT NULL,
    external_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    parser TEXT NOT NULL,
    digest TEXT NOT NULL,
    PRIMARY KEY(source_id,external_id,revision,parser),
    FOREIGN KEY(source_id,external_id,revision) REFERENCES observed_heads(source_id,external_id,revision)
);

CREATE TABLE property_names (
    space_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    label TEXT NOT NULL,
    property_key TEXT NOT NULL,
    PRIMARY KEY (space_id, schema_id, label, property_key)
);

CREATE TABLE schema_inbound_edits (
    space_id TEXT NOT NULL,
    source_schema TEXT NOT NULL,
    consumer_schema TEXT NOT NULL REFERENCES meta_schemas(id),
    slot_kind TEXT NOT NULL CHECK(slot_kind IN ('relation','ordered_set','property')),
    owner_id TEXT NOT NULL,
    slot_id TEXT NOT NULL,
    PRIMARY KEY(space_id,source_schema,consumer_schema,slot_kind,owner_id,slot_id),
    FOREIGN KEY(space_id,source_schema) REFERENCES schema_retirements(space_id,schema_id) ON DELETE CASCADE
);

-- Track exact source revisions behind the published page.
CREATE TABLE page_observation_index (
    id TEXT NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE,
    space_id TEXT NOT NULL,
    source_id TEXT NOT NULL,
    cursor TEXT NOT NULL,
    superseded BIGINT NOT NULL,
    PRIMARY KEY(id,source_id,cursor)
);

CREATE TABLE media_embeddings (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    model TEXT NOT NULL,
    chunk_id BIGINT NOT NULL,
    asset_ref TEXT NOT NULL,
    embedding BYTEA NOT NULL,
    PRIMARY KEY(space_id,model,chunk_id,asset_ref),
    FOREIGN KEY(chunk_id,model) REFERENCES search_embeddings(chunk_id,model) ON DELETE CASCADE
);

CREATE TABLE case_reviews (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    origin TEXT NOT NULL,
    case_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    token_id TEXT NOT NULL,
    payload_digest TEXT NOT NULL,
    payload TEXT NOT NULL,
    decision TEXT NOT NULL DEFAULT 'pending' CHECK(decision IN ('pending','declined','approved')),
    reviewer TEXT NOT NULL DEFAULT '',
    submitted_at BIGINT NOT NULL DEFAULT (unixepoch()),
    decided_at BIGINT NOT NULL DEFAULT 0,
    UNIQUE (space_id, origin, case_id, event_id),
    CHECK ((decision = 'pending') = (payload <> ''))
);

CREATE TABLE raw_receipts (
    source_id TEXT NOT NULL REFERENCES sources(id),
    external_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    space_id TEXT NOT NULL,
    digest TEXT NOT NULL,
    filename TEXT NOT NULL,
    PRIMARY KEY(source_id,external_id,revision,digest),
    FOREIGN KEY(space_id,digest) REFERENCES document_objects(space_id,digest)
);

-- Uniqueness constraints and query indexes

CREATE INDEX idx_spaces_status ON spaces (status);

CREATE INDEX idx_spaces_name ON spaces (name);

CREATE INDEX idx_sources_space_id ON sources (space_id);

CREATE INDEX idx_sources_status ON sources (status);

CREATE INDEX idx_wiki_pages_space_id ON wiki_pages (space_id);

CREATE INDEX idx_wiki_pages_status ON wiki_pages (status);

CREATE INDEX idx_refresh_runs_space_id ON refresh_runs (space_id);

CREATE INDEX library_space ON library_items(space_id,parent);

CREATE INDEX library_history ON library_updates(item_id,seq);

CREATE INDEX sessions_by_email ON sessions(email);

CREATE INDEX member_spaces ON members(email,space_id);

CREATE INDEX idx_meta_schemas_space_id ON meta_schemas (space_id);

CREATE INDEX idx_meta_schemas_status ON meta_schemas (status);

CREATE UNIQUE INDEX schema_keys ON meta_schemas(space_id, lower(schema_key)) WHERE status=1;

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

CREATE INDEX dependency_lookup ON source_metadata(source_id,cursor)
 WHERE strpos(attributes,'"@upstream"')>0;

CREATE INDEX newest_remote ON observed_heads(source_id,external_id,ordinal);

-- Find possible declarations without scanning every body on each read.
-- The parser rechecks the original before accepting a fact or ordinary prose.
CREATE INDEX marked_observations ON source_versions(source_id,cursor)
    WHERE strpos(content,'ares-facts')>0 AND (strpos(content,'```')>0 OR strpos(content,'~~~')>0);

CREATE INDEX directory_all ON wiki_pages(space_id,status,archived,updated_at,id);

CREATE INDEX directory_topic ON wiki_pages(space_id,status,archived,topic_id);

CREATE INDEX case_metadata_markers ON source_metadata(source_id,cursor)
    WHERE strpos(attributes,'"@upstream"')>0 OR strpos(attributes,'"@case"')>0;

CREATE INDEX access_obligations ON source_obligations(space_id,source_id,document_id)
    WHERE revision='' AND attempt LIKE 'access:%';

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

-- Evidence, access and delivery

CREATE VIEW library_case_heads AS
    SELECT s.space_id AS space_id,s.id AS source_id,s.sync_cursor AS revision,1 AS registered
    FROM case_documents c
    JOIN sources s ON s.space_id=c.space_id AND s.id=c.item_id AND s.status=1
    UNION ALL
    SELECT s.space_id AS space_id,s.id AS source_id,s.sync_cursor AS revision,0 AS registered
    FROM source_metadata m
    JOIN sources s ON s.id=m.source_id AND s.sync_cursor=m.cursor AND s.status=1
    WHERE (strpos(m.attributes,'"@upstream"')>0 OR strpos(m.attributes,'"@case"')>0)
      AND CASE WHEN (m.attributes IS JSON) THEN
          jsonb_typeof(m.attributes::jsonb->'@upstream') IS NOT NULL OR jsonb_typeof(m.attributes::jsonb->'@case') IS NOT NULL
          ELSE true END
      AND NOT EXISTS(SELECT 1 FROM case_documents c WHERE c.space_id=s.space_id AND c.item_id=s.id);

CREATE VIEW case_support_edges(space_id,child,parent,revision) AS
WITH case_inputs(space_id,source_id,refs) AS (
    SELECT h.space_id AS space_id,h.source_id AS source_id,
       CASE WHEN h.registered=0 OR m.attributes IS NULL OR NOT (m.attributes IS JSON) THEN ''
            WHEN json_extract(m.attributes,'$."@case"')='true'
             AND jsonb_typeof(m.attributes::jsonb->'@upstream')='string'
            THEN json_extract(m.attributes,'$."@upstream"')
            ELSE '' END AS refs
    FROM library_case_heads h
    LEFT JOIN source_metadata m ON m.source_id=h.source_id AND m.cursor=h.revision
)
SELECT c.space_id AS space_id,c.source_id AS child,
       CASE WHEN r.type='string' AND strpos(r.value,'@')>1
              AND strpos(r.value,'#')>strpos(r.value,'@')+1 AND length(trim(substr(r.value,strpos(r.value,'#')+1)))>0
            THEN substr(r.value,1,strpos(r.value,'@')-1) ELSE '' END AS parent,
       substr(r.value,strpos(r.value,'@')+1,greatest(0,strpos(r.value,'#')-strpos(r.value,'@')-1)) AS revision
    FROM case_inputs c, wiki_elements(
       CASE WHEN NOT (c.refs IS JSON) THEN '[null]'
            WHEN jsonb_typeof(c.refs::jsonb)='array' THEN c.refs
            ELSE '[null]' END) r;

-- Unsettled inputs block downstream material even before the next refresh.
CREATE VIEW unsettled_documents AS
WITH RECURSIVE
edges(space_id,child,parent,revision) AS MATERIALIZED (
    SELECT space_id,child,parent,revision FROM case_support_edges
),
waiting(space_id,source_id) AS (
    SELECT space_id,source_id FROM source_obligations
    WHERE document_id=source_id AND attempt='input'
    UNION
    SELECT o.space_id,c.source_id FROM source_obligations o
       JOIN connector_items c ON c.parent_id=o.source_id AND c.external_id=o.document_id
    WHERE c.state='active' AND (o.revision='' OR c.remote_cursor<>o.revision)
    UNION
    SELECT e.space_id,e.child FROM edges e
    LEFT JOIN sources p ON p.id=e.parent AND p.space_id=e.space_id AND p.status=1 AND p.sync_cursor=e.revision
    LEFT JOIN source_metadata m ON m.source_id=p.id AND m.cursor=p.sync_cursor
    WHERE e.parent='' OR m.source_id IS NULL
    UNION
    SELECT e.space_id,e.child FROM edges e
       JOIN waiting w ON w.space_id=e.space_id AND w.source_id=e.parent
)
SELECT space_id,source_id FROM waiting;

CREATE VIEW access_suspended_documents AS
WITH RECURSIVE blocked(space_id,source_id) AS (
    SELECT o.space_id,c.source_id FROM source_obligations o
    JOIN connector_items c ON c.parent_id=o.source_id AND c.external_id=o.document_id
    WHERE o.revision='' AND o.attempt LIKE 'access:%' AND c.state='active'
    UNION
    SELECT e.space_id,e.child FROM blocked b
    JOIN case_support_edges e ON e.space_id=b.space_id AND e.parent=b.source_id
)
SELECT space_id,source_id FROM blocked;

CREATE VIEW published_page_references AS
SELECT w.id,w.space_id,CAST(r.value AS TEXT) AS ref FROM wiki_pages w,wiki_elements(w.source_refs) r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.entries) e,wiki_elements(e.value::jsonb->>'evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.entries) e,
    wiki_elements(e.value::jsonb->>'support') g,wiki_elements(g.value::jsonb->>'required') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.entries) e,
    wiki_elements(e.value::jsonb->>'scopes') s,wiki_elements(s.value::jsonb->>'context_evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,wiki_elements(w.attribute_facts) f,wiki_elements(f.value::jsonb->>'evidence') r;

CREATE VIEW published_page_observations AS
SELECT r.id,r.space_id,split_part(r.ref,'@',1) AS source_id,
       split_part(split_part(r.ref,'@',2),'#',1) AS cursor,
       (NOT EXISTS (SELECT 1 FROM sources s WHERE s.id=split_part(r.ref,'@',1)
       AND s.space_id=r.space_id AND s.status=1 AND strpos(r.ref,s.id||'@'||s.sync_cursor||'#')=1))::int::bigint AS superseded
FROM published_page_references r WHERE r.ref IS NOT NULL;

CREATE VIEW unavailable_page_observations AS
SELECT id,source_id||'@'||cursor AS version FROM page_observation_index WHERE superseded=1
UNION
SELECT i.id,i.source_id||'@'||i.cursor FROM unsettled_documents u
JOIN page_observation_index i ON i.space_id=u.space_id AND i.source_id=u.source_id;

CREATE VIEW access_affected_pages AS
SELECT w.space_id,w.id,w.page_key FROM (SELECT DISTINCT id FROM unavailable_page_observations) b
JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW changed_page_state AS
WITH affected AS (
    SELECT id,jsonb_agg(version)::text AS missing FROM unavailable_page_observations GROUP BY id
)
SELECT w.id,w.space_id,w.page_key,b.missing,
    CASE WHEN NOT EXISTS (
        SELECT 1 FROM page_observation_index p WHERE p.id=w.id AND p.superseded=0
          AND p.source_id||'@'||p.cursor NOT IN (SELECT value FROM wiki_elements(b.missing))
    ) THEN '[]' ELSE (
        SELECT coalesce(jsonb_agg(jsonb_build_object('index',e.key,'refs',g.value::jsonb->'required')), '[]'::jsonb)::text
        FROM wiki_elements(w.entries) e CROSS JOIN wiki_elements(CASE
           WHEN jsonb_array_length(e.value::jsonb->'support')>0 THEN (e.value::jsonb->>'support')
           WHEN jsonb_array_length(e.value::jsonb->'evidence')=1 THEN jsonb_build_array(jsonb_build_object('required',e.value::jsonb->'evidence'))::text
           ELSE '[]' END) g
        WHERE jsonb_array_length(e.value::jsonb->'evidence')>0 AND jsonb_array_length(g.value::jsonb->'required')>0
          AND NOT EXISTS (
             SELECT 1 FROM wiki_elements(g.value::jsonb->>'required') r
             WHERE strpos(r.value,'#')=0 OR split_part(r.value,'#',1) IN
                 (SELECT value FROM wiki_elements(b.missing))
          )
          AND (coalesce(jsonb_array_length(e.value::jsonb->'scopes'),0)=0 OR EXISTS (
             SELECT 1 FROM wiki_elements(e.value::jsonb->>'scopes') s WHERE s.type='object' AND NOT EXISTS (
                 SELECT 1 FROM wiki_elements(s.value::jsonb->>'context_evidence') r
                 WHERE strpos(r.value,'#')=0 OR split_part(r.value,'#',1) IN
                    (SELECT value FROM wiki_elements(b.missing))
             )
          ))
    ) END AS survivors
FROM affected b JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW surviving_page_groups AS
SELECT b.id,json_extract(w.entries,'$['||(g.value::jsonb->>'index')||'].id') AS entry_id,
    json_extract(w.entries,'$['||(g.value::jsonb->>'index')||'].text') AS body, (g.value::jsonb->>'refs') AS refs
FROM changed_page_state b JOIN wiki_pages w ON w.id=b.id CROSS JOIN wiki_elements(b.survivors) g;

CREATE VIEW access_suspended_pages AS
SELECT space_id,id,page_key FROM changed_page_state WHERE survivors='[]';

CREATE VIEW denied_page_links AS
SELECT p.id FROM access_suspended_pages p WHERE p.id IN (
    SELECT i.id FROM access_suspended_documents d
    JOIN page_observation_index i ON i.space_id=d.space_id AND i.source_id=d.source_id
);

-- Only deliver pages whose evidence and access checks still hold.
CREATE VIEW deliverable_pages AS
WITH changed AS MATERIALIZED (SELECT id,survivors FROM changed_page_state)
SELECT w.id,w.space_id,w.page_key,w.schema_id,w.status,w.archived,w.updated_at,w.topic_id,
       CASE WHEN c.id IS NOT NULL THEN '部分原件待更新' ELSE w.title END AS title,
       CASE WHEN c.id IS NOT NULL THEN '' ELSE w.summary END AS summary,
       CASE WHEN c.id IS NOT NULL THEN 'pending' ELSE w.quality END AS quality,
       CASE WHEN c.id IS NOT NULL THEN '{}' ELSE w.attributes END AS attributes,
       CASE WHEN c.id IS NOT NULL THEN '{}' ELSE w.comparisons END AS comparisons,
       w.attribute_facts,w.entries
FROM wiki_pages w LEFT JOIN changed c ON c.id=w.id
WHERE c.id IS NULL OR c.survivors<>'[]';

CREATE VIEW visible_page_links AS
WITH changed AS MATERIALIZED (SELECT * FROM changed_page_state)
SELECT l.* FROM page_links l
LEFT JOIN changed source ON source.space_id=l.space_id AND source.page_key=l.from_key
LEFT JOIN changed dest ON dest.space_id=l.space_id AND dest.page_key=l.to_key
WHERE (dest.id IS NULL OR dest.survivors<>'[]') AND (source.id IS NULL OR (source.survivors<>'[]' AND (
    (l.kind='relation' AND EXISTS (
        SELECT 1 FROM wiki_pages w
        JOIN published_schemas p ON p.space_id=w.space_id AND p.schema_id=w.schema_id
        CROSS JOIN wiki_elements(w.attribute_facts) f
        CROSS JOIN wiki_elements(p.definition::jsonb->>'properties') d
        CROSS JOIN wiki_elements(CASE WHEN substr((f.value::jsonb->>'value'),1,1)='['
            THEN (f.value::jsonb->>'value') ELSE jsonb_build_array(f.value::jsonb->>'value')::text END) v
        WHERE w.id=source.id AND v.value=l.to_key
          AND (d.value::jsonb->>'value_type')='relation'
          AND (d.value::jsonb->>'key')=(f.value::jsonb->>'key')
          AND EXISTS (SELECT 1 FROM wiki_elements(f.value::jsonb->>'evidence') r
            WHERE split_part(r.value,'#',1) NOT IN (SELECT value FROM wiki_elements(source.missing)))
    ))
    OR (l.kind='inline' AND EXISTS (
        SELECT 1 FROM wiki_pages w CROSS JOIN wiki_elements(source.survivors) g
        WHERE w.id=source.id AND strpos(json_extract(w.entries,'$['||(g.value::jsonb->>'index')||'].text'),'[[wiki:'||l.to_key||'|')>0
    ))
)));

CREATE VIEW indexable_chunks AS
SELECT c.id,c.space_id,c.channel,c.index_stamp,c.payload
FROM search_chunks c JOIN spaces sp ON sp.id=c.space_id AND sp.status=1
WHERE (c.channel='raw' AND c.subject NOT IN (SELECT source_id FROM unsettled_documents) AND EXISTS (
    SELECT 1 FROM sources s WHERE s.id=c.subject AND s.space_id=c.space_id
      AND s.status=1 AND s.sync_cursor=c.cursor
)) OR (c.channel='wiki' AND EXISTS (
    SELECT 1 FROM wiki_pages w WHERE w.space_id=c.space_id AND w.page_key=c.subject
      AND w.status=1 AND w.archived=0 AND w.id NOT IN (SELECT id FROM access_affected_pages)
));

CREATE VIEW active_case_grants AS
    SELECT t.id,t.space_id,t.label,t.scopes,g.folder_id,l.title AS folder
    FROM agent_tokens t JOIN case_grants g ON t.id=g.token_id
    JOIN spaces p ON p.id=t.space_id
    JOIN library_items l ON l.id=g.folder_id AND l.space_id=t.space_id AND l.kind='folder'
    WHERE t.expires>unixepoch() AND p.status=1;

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
