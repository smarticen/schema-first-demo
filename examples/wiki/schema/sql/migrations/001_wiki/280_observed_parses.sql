CREATE TABLE observed_parses (
    source_id TEXT NOT NULL,
    external_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    parser TEXT NOT NULL,
    digest TEXT NOT NULL,
    PRIMARY KEY(source_id,external_id,revision,parser),
    FOREIGN KEY(source_id,external_id,revision) REFERENCES observed_heads(source_id,external_id,revision)
);

CREATE TABLE property_names (
    space_id TEXT NOT NULL,
    schema_id TEXT NOT NULL,
    label TEXT NOT NULL,
    property_key TEXT NOT NULL,
    PRIMARY KEY (space_id, schema_id, label, property_key)
);

CREATE TABLE schema_inbound_edits (
    space_id TEXT NOT NULL,
    source_schema TEXT NOT NULL,
    consumer_schema TEXT NOT NULL REFERENCES meta_schemas(id),
    slot_kind TEXT NOT NULL CHECK(slot_kind IN ('relation','ordered_set','property')),
    owner_id TEXT NOT NULL,
    slot_id TEXT NOT NULL,
    PRIMARY KEY(space_id,source_schema,consumer_schema,slot_kind,owner_id,slot_id),
    FOREIGN KEY(space_id,source_schema) REFERENCES schema_retirements(space_id,schema_id) ON DELETE CASCADE
);
