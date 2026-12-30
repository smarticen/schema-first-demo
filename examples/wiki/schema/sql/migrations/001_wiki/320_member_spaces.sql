
CREATE INDEX member_spaces ON members(email,space_id);

CREATE INDEX idx_meta_schemas_space_id ON meta_schemas (space_id);

CREATE INDEX idx_meta_schemas_status ON meta_schemas (status);
