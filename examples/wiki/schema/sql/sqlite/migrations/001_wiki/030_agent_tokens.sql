
CREATE TABLE agent_tokens (
    id TEXT PRIMARY KEY NOT NULL,
    space_id TEXT NOT NULL REFERENCES spaces(id),
    label TEXT NOT NULL,
    scopes TEXT NOT NULL,
    digest TEXT UNIQUE NOT NULL,
    expires INTEGER NOT NULL
);
