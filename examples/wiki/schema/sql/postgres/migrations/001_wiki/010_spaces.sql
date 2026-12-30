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
