-- Existing views are signed 64-bit integers. Do not reinterpret negative values.
CREATE TABLE IF NOT EXISTS __sf_resource_types (
  table_name TEXT NOT NULL PRIMARY KEY,
  field_types TEXT NOT NULL
);
INSERT INTO __sf_resource_types (table_name, field_types)
VALUES ('articles', '["publish_at:timestamp","published:bool","title:string","views:int64"]');
