
CREATE TABLE accepted_invitations (
    invitation_id TEXT PRIMARY KEY NOT NULL REFERENCES invitations(id),
    space_id TEXT NOT NULL,
    email TEXT NOT NULL
);

CREATE TABLE search_epochs (
    space_id TEXT PRIMARY KEY NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    token TEXT NOT NULL
);
