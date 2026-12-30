
CREATE TABLE raw_receipts (
    source_id TEXT NOT NULL REFERENCES sources(id),
    external_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    space_id TEXT NOT NULL,
    digest TEXT NOT NULL,
    filename TEXT NOT NULL,
    PRIMARY KEY(source_id,external_id,revision,digest),
    FOREIGN KEY(space_id,digest) REFERENCES document_objects(space_id,digest)
);

-- Uniqueness constraints and query indexes

CREATE INDEX idx_spaces_status ON spaces (status);

CREATE INDEX idx_spaces_name ON spaces (name);

CREATE INDEX idx_sources_space_id ON sources (space_id);

CREATE INDEX idx_sources_status ON sources (status);

CREATE INDEX idx_wiki_pages_space_id ON wiki_pages (space_id);

CREATE INDEX idx_wiki_pages_status ON wiki_pages (status);

CREATE INDEX idx_refresh_runs_space_id ON refresh_runs (space_id);

CREATE INDEX library_space ON library_items(space_id,parent);

CREATE INDEX library_history ON library_updates(item_id,seq);
