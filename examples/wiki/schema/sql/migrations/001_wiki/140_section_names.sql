CREATE TABLE section_names (
    space_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    label TEXT NOT NULL,
    block_key TEXT NOT NULL,
    PRIMARY KEY(space_id,schema_id,label)
);

CREATE TABLE retired_keys (
    space_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    item_key TEXT NOT NULL,
    PRIMARY KEY(space_id,schema_id,kind,item_key)
);

CREATE TABLE retired_entries (
    space_id TEXT NOT NULL,
    page_key TEXT NOT NULL,
    entry_id TEXT NOT NULL,
    PRIMARY KEY(space_id,page_key,entry_id)
);
