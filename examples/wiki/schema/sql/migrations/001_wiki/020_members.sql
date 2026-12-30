
CREATE TABLE members (
    space_id TEXT NOT NULL REFERENCES spaces(id),
    email TEXT NOT NULL,
    role TEXT NOT NULL,
    PRIMARY KEY(space_id,email)
);
