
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
