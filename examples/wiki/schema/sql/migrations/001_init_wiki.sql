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

CREATE INDEX idx_spaces_status ON spaces (status);
CREATE INDEX idx_spaces_name ON spaces (name);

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

CREATE INDEX idx_sources_space_id ON sources (space_id);
CREATE INDEX idx_sources_status ON sources (status);

CREATE TABLE meta_schemas (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    schema_key TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    properties TEXT NOT NULL DEFAULT '[]',
    blocks TEXT NOT NULL DEFAULT '[]',
    status INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX idx_meta_schemas_space_id ON meta_schemas (space_id);
CREATE INDEX idx_meta_schemas_status ON meta_schemas (status);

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
    updated_at TEXT NOT NULL
);

CREATE INDEX idx_wiki_pages_space_id ON wiki_pages (space_id);
CREATE INDEX idx_wiki_pages_status ON wiki_pages (status);

CREATE TABLE refresh_runs (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    phase TEXT NOT NULL DEFAULT 'sync',
    state TEXT NOT NULL DEFAULT 'running',
    changed_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0,
    error_summary TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL,
    finished_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_refresh_runs_space_id ON refresh_runs (space_id);
