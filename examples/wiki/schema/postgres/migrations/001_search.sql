-- Apply once as the database owner. The runtime role needs only schema USAGE
-- and table DML. No grant, source document, answer or session lives here.
CREATE EXTENSION IF NOT EXISTS vector;
CREATE SCHEMA IF NOT EXISTS wiki_search;
CREATE TABLE IF NOT EXISTS wiki_search.heads (
    space_id text PRIMARY KEY,
    snapshot text NOT NULL,
    model text NOT NULL
);
CREATE TABLE IF NOT EXISTS wiki_search.fragments (
    space_id text NOT NULL REFERENCES wiki_search.heads(space_id) ON DELETE CASCADE,
    chunk_id bigint NOT NULL,
    stamp text NOT NULL,
    channel text NOT NULL CHECK (channel IN ('wiki', 'raw')),
    terms tsvector NOT NULL,
    embedding vector,
    PRIMARY KEY (space_id,chunk_id)
);
CREATE INDEX IF NOT EXISTS fragments_terms ON wiki_search.fragments USING gin (terms);
CREATE INDEX IF NOT EXISTS fragments_channel ON wiki_search.fragments (space_id, channel);
-- The reference Chinese-CLIP encoder emits 512-dimensional unit vectors. Operators
-- can add another expression index for their model. The exact SQL path
-- deliberately scans all eligible points before hard filters and RRF.
CREATE INDEX IF NOT EXISTS fragments_cn_clip ON wiki_search.fragments
    USING hnsw ((embedding::vector(512)) vector_cosine_ops)
    WHERE vector_dims(embedding)=512;
