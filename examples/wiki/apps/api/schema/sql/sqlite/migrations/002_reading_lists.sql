-- Reading lists belong to a single active member. Never snapshot page text.
CREATE TABLE reading_lists (
    id TEXT NOT NULL PRIMARY KEY,
    space_id TEXT NOT NULL,
    owner_email TEXT NOT NULL,
    title TEXT NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 80),
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    FOREIGN KEY (space_id, owner_email) REFERENCES members(space_id, email) ON DELETE CASCADE,
    UNIQUE (space_id, owner_email, title)
);

CREATE INDEX reading_lists_by_reader ON reading_lists(space_id, owner_email, created_at DESC, id DESC);

CREATE TABLE reading_list_pages (
    list_id TEXT NOT NULL REFERENCES reading_lists(id) ON DELETE CASCADE,
    page_id TEXT NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE,
    is_read INTEGER NOT NULL DEFAULT 0 CHECK (is_read IN (0, 1)),
    added_at TEXT NOT NULL,
    PRIMARY KEY (list_id, page_id)
);

CREATE INDEX reading_list_pages_by_page ON reading_list_pages(page_id);
