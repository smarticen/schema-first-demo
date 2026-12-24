ALTER TABLE accounts ADD COLUMN verified INTEGER NOT NULL DEFAULT 0;
DELETE FROM sessions;
CREATE TABLE email_actions (
 email TEXT NOT NULL REFERENCES accounts(email),
 purpose TEXT NOT NULL,
 digest TEXT NOT NULL UNIQUE,
 expires INTEGER NOT NULL,
 PRIMARY KEY(email,purpose)
);
