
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
