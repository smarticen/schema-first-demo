-- name: RecordStatements :exec
INSERT OR IGNORE INTO source_declarations(source_id,cursor,parser,payload,issue) VALUES(?,?,?,?,?);

-- name: OpenObligation :exec
INSERT OR IGNORE INTO source_obligations(space_id,source_id,document_id,revision,attempt,topic_id,detail) VALUES(?,?,?,?,?,?,?);
