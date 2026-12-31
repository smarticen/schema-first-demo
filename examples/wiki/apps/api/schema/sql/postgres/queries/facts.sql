-- name: RecordStatements :exec
INSERT INTO source_declarations(source_id,cursor,parser,payload,issue) VALUES($1,$2,$3,$4,$5)
ON CONFLICT DO NOTHING;

-- name: OpenObligation :exec
INSERT INTO source_obligations(space_id,source_id,document_id,revision,attempt,topic_id,detail) VALUES($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT DO NOTHING;
