
CREATE TABLE library_member_grants (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    space_id TEXT NOT NULL,
    email TEXT NOT NULL,
    UNIQUE(space_id,email)
);

-- The remote revision is opaque. Keep the parser identity in a separate column.
