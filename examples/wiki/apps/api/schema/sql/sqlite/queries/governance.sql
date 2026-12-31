-- name: NewEvidence :exec
INSERT OR IGNORE INTO entry_evidence(space_id,page_key,entry_id,source_id,cursor,anchor) VALUES(?,?,?,?,?,?);

-- name: Issues :many
SELECT kind,page_key,source_id,schema_id,detail,evidence FROM governance_issues g WHERE g.space_id=?
  AND NOT EXISTS(SELECT 1 FROM access_suspended_pages p WHERE p.space_id=g.space_id AND p.page_key=g.page_key)
  AND NOT EXISTS(SELECT 1 FROM unsettled_documents d WHERE d.space_id=g.space_id AND
    (d.source_id=g.source_id OR EXISTS(SELECT 1 FROM json_each(g.evidence) WHERE instr(value,d.source_id||'@')=1)))
ORDER BY kind,page_key,source_id;

-- name: GovernanceConnectorProblems :many
WITH active AS MATERIALIZED (
  SELECT id,name,space_id FROM sources WHERE sources.space_id=? AND status=1
    AND coalesce(json_extract(config,'$.paused'),'')<>'true'
    AND id NOT IN (SELECT source_id FROM access_suspended_documents)
)
SELECT s.id,s.name,p.external_id,p.detail,coalesce(child.id,''),coalesce(child.name,'')
FROM active s JOIN connector_issues p ON p.parent_id=s.id
LEFT JOIN connector_items i ON i.parent_id=s.id AND i.external_id=p.external_id
LEFT JOIN active child ON child.id=i.source_id
WHERE i.parent_id IS NULL OR (i.state='active' AND child.id IS NOT NULL)
UNION ALL
SELECT DISTINCT s.id,s.name,'',json_object('kind','source_sync_failed','message','部分原件尚未完成权限核对'),'',''
FROM active s JOIN connector_items i ON i.parent_id=s.id AND i.state='active'
JOIN access_suspended_documents b ON b.space_id=s.space_id AND b.source_id=i.source_id
WHERE NOT EXISTS (SELECT 1 FROM connector_issues p WHERE p.parent_id=s.id AND p.external_id='')
ORDER BY 1,3;
