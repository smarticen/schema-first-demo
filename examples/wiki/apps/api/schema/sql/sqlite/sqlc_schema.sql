-- Catalog metadata for sqlc only. Never run this file as a migration.
-- SQLite provides the database list and the hidden FTS5 columns at runtime.
CREATE TABLE pragma_database_list (name TEXT NOT NULL, file TEXT NOT NULL);
ALTER TABLE search_lex ADD COLUMN rowid INTEGER NOT NULL;
ALTER TABLE search_lex ADD COLUMN search_lex TEXT NOT NULL;
