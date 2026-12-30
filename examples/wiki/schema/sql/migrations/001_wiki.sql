-- Workspace, original documents, knowledge governance and retrieval

CREATE TABLE spaces (
    id TEXT NOT NULL PRIMARY KEY,
    slug TEXT NOT NULL DEFAULT '' UNIQUE,
    name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    refresh_schedule TEXT NOT NULL DEFAULT 'manual',
    version INTEGER NOT NULL DEFAULT 1,
    status INTEGER NOT NULL DEFAULT 1,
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
    status INTEGER NOT NULL DEFAULT 1,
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
    version INTEGER NOT NULL DEFAULT 1,
    source_refs TEXT NOT NULL DEFAULT '[]',
    status INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    schema_id TEXT NOT NULL DEFAULT '',
    attributes TEXT NOT NULL DEFAULT '{}',
    entries TEXT NOT NULL DEFAULT '[]',
    archived INTEGER NOT NULL DEFAULT 0,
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
    changed_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0,
    error_summary TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL,
    finished_at TEXT NOT NULL DEFAULT '',
    withdrawn_count INTEGER NOT NULL DEFAULT 0,
    publication_count INTEGER NOT NULL DEFAULT 0,
    source_results TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE invitations (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    email TEXT NOT NULL,
    role TEXT NOT NULL,
    digest TEXT NOT NULL UNIQUE,
    expires INTEGER NOT NULL,
    accepted INTEGER NOT NULL DEFAULT 0,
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
    expires INTEGER NOT NULL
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
    page_version INTEGER NOT NULL,
    schema_id TEXT NOT NULL,
    schema_version INTEGER NOT NULL
);

CREATE TABLE refresh_failures (
    run_id TEXT NOT NULL REFERENCES refresh_runs(id),
    source_id TEXT NOT NULL,
    PRIMARY KEY(run_id,source_id)
);

CREATE TABLE audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    space_id TEXT NOT NULL,
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    target_id TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- A collaborative draft and its last completed revision have independent lifetimes.
CREATE TABLE library_items (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    parent TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    kind TEXT NOT NULL,
    author TEXT NOT NULL,
    created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_body TEXT NOT NULL DEFAULT '',
    creator_principal TEXT NOT NULL DEFAULT ''
);

CREATE TABLE library_updates (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id TEXT NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    mutation TEXT NOT NULL,
    payload BLOB NOT NULL,
    UNIQUE(item_id,mutation)
);

CREATE TABLE library_presence (
    item_id TEXT NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    client TEXT NOT NULL,
    author TEXT NOT NULL,
    focus TEXT NOT NULL,
    seen INTEGER NOT NULL,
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
    expires INTEGER NOT NULL
);

CREATE TABLE email_actions (
    email TEXT NOT NULL REFERENCES accounts(email),
    purpose TEXT NOT NULL,
    digest TEXT NOT NULL UNIQUE,
    expires INTEGER NOT NULL,
    PRIMARY KEY(email,purpose)
);

-- This is the editable target. A refresh publishes a frozen definition atomically.
CREATE TABLE meta_schemas (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_key TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    properties TEXT NOT NULL DEFAULT '[]',
    blocks TEXT NOT NULL DEFAULT '[]',
    kind TEXT NOT NULL DEFAULT 'entity',
    instance_policy TEXT NOT NULL DEFAULT 'free',
    instance_list TEXT NOT NULL DEFAULT '',
    status INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    hint TEXT NOT NULL DEFAULT '',
    backfill INTEGER NOT NULL DEFAULT 0,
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
    id INTEGER PRIMARY KEY AUTOINCREMENT,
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
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    channel TEXT NOT NULL CHECK (channel IN ('raw','wiki')),
    subject TEXT NOT NULL,
    item TEXT NOT NULL,
    cursor TEXT NOT NULL,
    payload TEXT NOT NULL,
    visual BLOB,
    index_stamp TEXT NOT NULL DEFAULT '',
    UNIQUE(space_id,channel,subject,item)
);

CREATE VIRTUAL TABLE search_lex USING fts5(title, fragment, tokenize = 'unicode61 remove_diacritics 2');

CREATE TABLE search_embeddings (
    chunk_id INTEGER NOT NULL REFERENCES search_chunks(id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    embedding BLOB NOT NULL,
    PRIMARY KEY(chunk_id,model)
);

CREATE TABLE library_checkpoints (
    item_id TEXT PRIMARY KEY NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL,
    payload BLOB NOT NULL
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
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(space_id,page_key,entry_id)
);

-- Validate a candidate against the input, permission epoch and active refresh.
CREATE TABLE publication_fences (
    space_id TEXT PRIMARY KEY NOT NULL REFERENCES spaces(id),
    generation INTEGER NOT NULL DEFAULT 0,
    input_generation INTEGER NOT NULL DEFAULT 0,
    active_run TEXT NOT NULL DEFAULT '',
    published_input INTEGER NOT NULL DEFAULT -1,
    permission_epoch INTEGER NOT NULL DEFAULT 0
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
    content BLOB NOT NULL,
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
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(space_id,origin,case_id,event_id),
    FOREIGN KEY(space_id,origin,case_id) REFERENCES case_documents(space_id,origin,case_id)
);

CREATE TABLE publication_routes (
    source_id TEXT NOT NULL REFERENCES sources(id),
    route_key TEXT NOT NULL,
    page_id TEXT NOT NULL REFERENCES wiki_pages(id),
    cursor TEXT NOT NULL,
    page_version INTEGER NOT NULL,
    schema_id TEXT NOT NULL,
    schema_version INTEGER NOT NULL,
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
    chunk_id INTEGER NOT NULL REFERENCES search_chunks(id) ON DELETE CASCADE,
    asset_ref TEXT NOT NULL,
    visual BLOB NOT NULL,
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
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(parent_id,external_id)
);

-- The topic survives page moves. Retired identities remain reserved.
CREATE TABLE topic_registry (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    topic_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    identity_key TEXT NOT NULL,
    page_key TEXT NOT NULL,
    retired INTEGER NOT NULL DEFAULT 0,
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
    ordinal INTEGER NOT NULL DEFAULT 0,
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
    id INTEGER PRIMARY KEY AUTOINCREMENT,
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
    superseded INTEGER NOT NULL,
    PRIMARY KEY(id,source_id,cursor)
);

CREATE TABLE media_embeddings (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    model TEXT NOT NULL,
    chunk_id INTEGER NOT NULL,
    asset_ref TEXT NOT NULL,
    embedding BLOB NOT NULL,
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
    submitted_at INTEGER NOT NULL DEFAULT (unixepoch()),
    decided_at INTEGER NOT NULL DEFAULT 0,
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

CREATE INDEX session_user ON sessions(email);

CREATE INDEX member_spaces ON members(email,space_id);

CREATE INDEX idx_meta_schemas_space_id ON meta_schemas (space_id);

CREATE INDEX idx_meta_schemas_status ON meta_schemas (status);

CREATE UNIQUE INDEX schema_keys ON meta_schemas(space_id, schema_key COLLATE NOCASE) WHERE status=1;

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
 WHERE instr(attributes,'"@upstream"')>0;

CREATE INDEX newest_remote ON observed_heads(source_id,external_id,ordinal);

-- Find possible declarations without scanning every body on each read.
-- The parser rechecks the original before accepting a fact or ordinary prose.
CREATE INDEX marked_observations ON source_versions(source_id,cursor)
    WHERE instr(content,'ares-facts')>0 AND (instr(content,'```')>0 OR instr(content,'~~~')>0);

CREATE INDEX directory_all ON wiki_pages(space_id,status,archived,updated_at,id);

CREATE INDEX directory_topic ON wiki_pages(space_id,status,archived,topic_id);

CREATE INDEX case_metadata_markers ON source_metadata(source_id,cursor)
    WHERE instr(attributes,'"@upstream"')>0 OR instr(attributes,'"@case"')>0;

CREATE INDEX access_obligations ON source_obligations(space_id,source_id,document_id)
    WHERE revision='' AND attempt GLOB 'access:*';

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
    CROSS JOIN sources s ON s.space_id=c.space_id AND s.id=c.item_id AND s.status=1
    UNION ALL
    SELECT s.space_id AS space_id,s.id AS source_id,s.sync_cursor AS revision,0 AS registered
    FROM source_metadata m
    CROSS JOIN sources s ON s.id=m.source_id AND s.sync_cursor=m.cursor AND s.status=1
    WHERE (instr(m.attributes,'"@upstream"')>0 OR instr(m.attributes,'"@case"')>0)
      AND CASE WHEN json_valid(m.attributes) THEN
          json_type(m.attributes,'$."@upstream"') IS NOT NULL OR json_type(m.attributes,'$."@case"') IS NOT NULL
          ELSE 1 END
      AND NOT EXISTS(SELECT 1 FROM case_documents c WHERE c.space_id=s.space_id AND c.item_id=s.id);

CREATE VIEW case_support_edges(space_id,child,parent,revision) AS
WITH case_inputs(space_id,source_id,refs) AS (
    SELECT h.space_id AS space_id,h.source_id AS source_id,
       CASE WHEN h.registered=0 OR m.attributes IS NULL OR NOT json_valid(m.attributes) THEN ''
            WHEN json_extract(m.attributes,'$."@case"')='true'
             AND json_type(m.attributes,'$."@upstream"')='text'
            THEN json_extract(m.attributes,'$."@upstream"')
            ELSE '' END AS refs
    FROM library_case_heads h
    LEFT JOIN source_metadata m ON m.source_id=h.source_id AND m.cursor=h.revision
)
SELECT c.space_id AS space_id,c.source_id AS child,
       CASE WHEN r.type='text' AND instr(r.value,'@')>1
              AND instr(r.value,'#')>instr(r.value,'@')+1 AND length(trim(substr(r.value,instr(r.value,'#')+1)))>0
            THEN substr(r.value,1,instr(r.value,'@')-1) ELSE '' END AS parent,
       substr(r.value,instr(r.value,'@')+1,instr(r.value,'#')-instr(r.value,'@')-1) AS revision
    FROM case_inputs c, json_each(
       CASE WHEN NOT json_valid(c.refs) THEN '[null]'
            WHEN json_type(c.refs)='array' THEN c.refs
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
    CROSS JOIN connector_items c ON c.parent_id=o.source_id AND c.external_id=o.document_id
    WHERE o.revision='' AND o.attempt GLOB 'access:*' AND c.state='active'
    UNION
    SELECT e.space_id,e.child FROM blocked b
    CROSS JOIN case_support_edges e ON e.space_id=b.space_id AND e.parent=b.source_id
)
SELECT space_id,source_id FROM blocked;

CREATE VIEW published_page_references AS
SELECT w.id,w.space_id,CAST(r.value AS TEXT) AS ref FROM wiki_pages w,json_each(w.source_refs) r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.entries) e,json_each(e.value,'$.evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.entries) e,
    json_each(e.value,'$.support') g,json_each(g.value,'$.required') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.entries) e,
    json_each(e.value,'$.scopes') s,json_each(s.value,'$.context_evidence') r
UNION ALL
SELECT w.id,w.space_id,CAST(r.value AS TEXT) FROM wiki_pages w,json_each(w.attribute_facts) f,json_each(f.value,'$.evidence') r;

CREATE VIEW published_page_observations AS
SELECT r.id,r.space_id,substr(r.ref,1,instr(r.ref,'@')-1) AS source_id,
       substr(r.ref,instr(r.ref,'@')+1,instr(r.ref,'#')-instr(r.ref,'@')-1) AS cursor,
       NOT EXISTS (SELECT 1 FROM sources s WHERE s.id=substr(r.ref,1,instr(r.ref,'@')-1)
       AND s.space_id=r.space_id AND s.status=1 AND instr(r.ref,s.id||'@'||s.sync_cursor||'#')=1) AS superseded
FROM published_page_references r WHERE r.ref IS NOT NULL;

CREATE VIEW unavailable_page_observations AS
SELECT id,source_id||'@'||cursor AS version FROM page_observation_index WHERE superseded=1
UNION
SELECT i.id,i.source_id||'@'||i.cursor FROM unsettled_documents u
CROSS JOIN page_observation_index i ON i.space_id=u.space_id AND i.source_id=u.source_id;

CREATE VIEW access_affected_pages AS
SELECT w.space_id,w.id,w.page_key FROM (SELECT DISTINCT id FROM unavailable_page_observations) b
CROSS JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW changed_page_state AS
WITH affected AS (
    SELECT id,json_group_array(version) AS missing FROM unavailable_page_observations GROUP BY id
)
SELECT w.id,w.space_id,w.page_key,b.missing,
    CASE WHEN NOT EXISTS (
        SELECT 1 FROM page_observation_index p WHERE p.id=w.id AND p.superseded=0
          AND p.source_id||'@'||p.cursor NOT IN (SELECT value FROM json_each(b.missing))
    ) THEN '[]' ELSE (
        SELECT json_group_array(json_object('index',e.key,'refs',json_extract(g.value,'$.required')))
        FROM json_each(w.entries) e CROSS JOIN json_each(CASE
           WHEN json_array_length(e.value,'$.support')>0 THEN json_extract(e.value,'$.support')
           WHEN json_array_length(e.value,'$.evidence')=1 THEN json_array(json_object('required',json_extract(e.value,'$.evidence')))
           ELSE '[]' END) g
        WHERE json_array_length(e.value,'$.evidence')>0 AND json_array_length(g.value,'$.required')>0
          AND NOT EXISTS (
             SELECT 1 FROM json_each(g.value,'$.required') r
             WHERE instr(r.value,'#')=0 OR substr(r.value,1,instr(r.value,'#')-1) IN
                 (SELECT value FROM json_each(b.missing))
          )
          AND (coalesce(json_array_length(e.value,'$.scopes'),0)=0 OR EXISTS (
             SELECT 1 FROM json_each(e.value,'$.scopes') s WHERE s.type='object' AND NOT EXISTS (
                 SELECT 1 FROM json_each(s.value,'$.context_evidence') r
                 WHERE instr(r.value,'#')=0 OR substr(r.value,1,instr(r.value,'#')-1) IN
                    (SELECT value FROM json_each(b.missing))
             )
          ))
    ) END AS survivors
FROM affected b CROSS JOIN wiki_pages w ON w.id=b.id AND w.status=1;

CREATE VIEW surviving_page_groups AS
SELECT b.id,json_extract(w.entries,'$['||json_extract(g.value,'$.index')||'].id') AS entry_id,
    json_extract(w.entries,'$['||json_extract(g.value,'$.index')||'].text') AS body, json_extract(g.value,'$.refs') AS refs
FROM changed_page_state b CROSS JOIN wiki_pages w ON w.id=b.id CROSS JOIN json_each(b.survivors) g;

CREATE VIEW access_suspended_pages AS
SELECT space_id,id,page_key FROM changed_page_state WHERE survivors='[]';

CREATE VIEW denied_page_links AS
SELECT p.id FROM access_suspended_pages p WHERE p.id IN (
    SELECT i.id FROM access_suspended_documents d
    CROSS JOIN page_observation_index i ON i.space_id=d.space_id AND i.source_id=d.source_id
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
        CROSS JOIN published_schemas p ON p.space_id=w.space_id AND p.schema_id=w.schema_id
        CROSS JOIN json_each(w.attribute_facts) f
        CROSS JOIN json_each(p.definition,'$.properties') d
        CROSS JOIN json_each(CASE WHEN substr(json_extract(f.value,'$.value'),1,1)='['
            THEN json_extract(f.value,'$.value') ELSE json_array(json_extract(f.value,'$.value')) END) v
        WHERE w.id=source.id AND v.value=l.to_key
          AND json_extract(d.value,'$.value_type')='relation'
          AND json_extract(d.value,'$.key')=json_extract(f.value,'$.key')
          AND EXISTS (SELECT 1 FROM json_each(f.value,'$.evidence') r
            WHERE substr(r.value,1,instr(r.value,'#')-1) NOT IN (SELECT value FROM json_each(source.missing)))
    ))
    OR (l.kind='inline' AND EXISTS (
        SELECT 1 FROM wiki_pages w CROSS JOIN json_each(source.survivors) g
        WHERE w.id=source.id AND instr(json_extract(w.entries,'$['||json_extract(g.value,'$.index')||'].text'),'[[wiki:'||l.to_key||'|')>0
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
