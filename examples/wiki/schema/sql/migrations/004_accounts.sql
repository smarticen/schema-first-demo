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
CREATE INDEX session_user ON sessions(email);
CREATE UNIQUE INDEX single_space_owner ON members(space_id) WHERE role='owner';
CREATE INDEX member_spaces ON members(email,space_id);
UPDATE invitations SET accepted=1 WHERE accepted=0;
DELETE FROM library_presence;
