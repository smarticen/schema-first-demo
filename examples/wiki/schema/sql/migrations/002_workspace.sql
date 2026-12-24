CREATE TABLE invitations (
    id TEXT PRIMARY KEY NOT NULL, space_id TEXT NOT NULL REFERENCES spaces(id), email TEXT NOT NULL,
    role TEXT NOT NULL, digest TEXT NOT NULL UNIQUE, expires INTEGER NOT NULL, accepted INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE members (
    space_id TEXT NOT NULL REFERENCES spaces(id), email TEXT NOT NULL, role TEXT NOT NULL, PRIMARY KEY(space_id,email)
);
CREATE TABLE agent_tokens (
    id TEXT PRIMARY KEY NOT NULL, space_id TEXT NOT NULL REFERENCES spaces(id), label TEXT NOT NULL,
    scopes TEXT NOT NULL, digest TEXT UNIQUE NOT NULL, expires INTEGER NOT NULL
);
CREATE TABLE source_versions (
    source_id TEXT NOT NULL REFERENCES sources(id), cursor TEXT NOT NULL, content TEXT NOT NULL,
    origin TEXT NOT NULL, product TEXT NOT NULL, asset TEXT NOT NULL, PRIMARY KEY(source_id,cursor)
);
CREATE TABLE publications (
    source_id TEXT PRIMARY KEY NOT NULL REFERENCES sources(id), page_id TEXT NOT NULL REFERENCES wiki_pages(id),
    cursor TEXT NOT NULL, page_version INTEGER NOT NULL, schema_id TEXT NOT NULL, schema_version INTEGER NOT NULL
);
CREATE TABLE refresh_failures (
    run_id TEXT NOT NULL REFERENCES refresh_runs(id), source_id TEXT NOT NULL, PRIMARY KEY(run_id,source_id)
);
CREATE TABLE audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT, space_id TEXT NOT NULL, actor TEXT NOT NULL, action TEXT NOT NULL,
    target_id TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
