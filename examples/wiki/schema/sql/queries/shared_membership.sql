-- name: GetMemberRole :one
SELECT role FROM members JOIN spaces ON space_id=id WHERE id=sqlc.arg('id') AND email=sqlc.arg('email') AND status=1;

-- name: GetSourceSpace :one
SELECT space_id FROM sources WHERE id=sqlc.arg('id');

-- name: GetSchemaSpace :one
SELECT space_id FROM meta_schemas WHERE id=sqlc.arg('id');

-- name: GetPageSpace :one
SELECT space_id FROM wiki_pages WHERE id=sqlc.arg('id');

-- name: GetRunSpace :one
SELECT space_id FROM refresh_runs WHERE id=sqlc.arg('id');

-- name: ListSpaceRoster :many
SELECT m.email,coalesce(a.name,''),m.role,'' AS invitation_id FROM members m LEFT JOIN accounts a ON a.email=m.email WHERE m.space_id=sqlc.arg('space_id') UNION ALL SELECT email,'',role,id FROM invitations WHERE invitations.space_id=sqlc.arg('invitation_space') AND accepted=0 AND expires>unixepoch();

-- name: AddSpaceOwner :exec
INSERT INTO members(space_id,email,role) VALUES(sqlc.arg('space_id'),sqlc.arg('email'),'owner');

-- name: CancelInvitation :execresult
UPDATE invitations SET accepted=1 WHERE space_id=sqlc.arg('space_id') AND id=sqlc.arg('id') AND accepted=0 AND (CAST(sqlc.arg(actor_role) AS TEXT)='owner' OR (invited_by=sqlc.arg('invited_by') AND role='viewer'));

-- name: RemoveMember :execresult
DELETE FROM members WHERE space_id=sqlc.arg('space_id') AND email=sqlc.arg('email');

-- name: DemoteOwner :execresult
UPDATE members SET role='admin' WHERE space_id=sqlc.arg('space_id') AND email=sqlc.arg('email');

-- name: SetMemberRole :execresult
UPDATE members SET role=sqlc.arg('role') WHERE space_id=sqlc.arg('space_id') AND email=sqlc.arg('email');

-- name: RecordAuditEvent :exec
INSERT INTO audit_log(space_id,actor,action,target_id) VALUES(sqlc.arg('space_id'),sqlc.arg('actor'),sqlc.arg('action'),sqlc.arg('target_id'));

-- name: ExpireInvitations :exec
UPDATE invitations SET accepted=1 WHERE space_id=sqlc.arg('space_id') AND email=sqlc.arg('email');

-- name: CreateInvitation :exec
INSERT INTO invitations(id,space_id,email,role,digest,expires,invited_by) VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('email'),sqlc.arg('role'),sqlc.arg('digest'),sqlc.arg('expires'),sqlc.arg('invited_by'));

-- name: AcceptInvitation :one
UPDATE invitations SET accepted=1 WHERE digest=sqlc.arg('digest') AND invitations.email=sqlc.arg('email') AND accepted=0 AND expires>unixepoch() AND space_id IN (SELECT id FROM spaces WHERE status=1) AND EXISTS (SELECT 1 FROM members m WHERE m.space_id=invitations.space_id AND m.email=invitations.invited_by AND (m.role='owner' OR (m.role='admin' AND invitations.role='viewer'))) RETURNING space_id,role,email;

-- name: AddInvitedMember :execresult
INSERT INTO members(space_id,email,role) VALUES(sqlc.arg('space_id'),sqlc.arg('email'),sqlc.arg('role')) ON CONFLICT(space_id,email) DO NOTHING;

-- name: IssueAgentToken :exec
INSERT INTO agent_tokens(id,space_id,label,scopes,digest,expires) VALUES(sqlc.arg('id'),sqlc.arg('space_id'),sqlc.arg('label'),sqlc.arg('scopes'),sqlc.arg('digest'),sqlc.arg('expires'));

-- name: PersonalSpace :exec
INSERT INTO personal_spaces(email,space_id) VALUES(sqlc.arg('email'),sqlc.arg('space_id'));

-- name: IsPersonal :one
SELECT EXISTS(SELECT 1 FROM personal_spaces WHERE space_id=sqlc.arg('space_id'));

-- name: InvitationsFor :many
SELECT i.id,s.name,coalesce(a.name,i.invited_by),i.role,i.expires FROM invitations i JOIN spaces s ON s.id=i.space_id
LEFT JOIN accounts a ON a.email=i.invited_by WHERE s.status=1 AND i.email=sqlc.arg('email') AND i.accepted=0 AND i.expires>unixepoch()
AND NOT EXISTS(SELECT 1 FROM members m WHERE m.space_id=s.id AND m.email=i.email) ORDER BY i.expires DESC;

-- name: InvitationDigest :one
SELECT digest FROM invitations WHERE invitations.email=sqlc.arg('email') AND invitations.id=sqlc.arg('id') AND ((accepted=0 AND expires>unixepoch()) OR EXISTS (SELECT 1 FROM accepted_invitations a WHERE a.invitation_id=invitations.id));

-- name: ValidFolder :one
SELECT EXISTS(SELECT 1 FROM library_items WHERE id=sqlc.arg('id') AND space_id=sqlc.arg('space_id') AND kind='folder');

-- name: OwnerCount :one
SELECT count(*) FROM members WHERE space_id=sqlc.arg('space_id') AND role='owner';

-- name: PersonalOwner :one
SELECT EXISTS(SELECT 1 FROM personal_spaces WHERE space_id=sqlc.arg('space_id') AND email=sqlc.arg('email'));

-- name: AcceptedInvite :one
SELECT a.space_id,m.role FROM accepted_invitations a JOIN members m ON m.email=a.email AND m.space_id=a.space_id JOIN spaces p ON p.id=a.space_id WHERE a.invitation_id=(SELECT id FROM invitations WHERE digest=sqlc.arg('digest')) AND a.email=sqlc.arg('email') AND p.status=1;

-- name: AcceptReceipt :execresult
INSERT INTO accepted_invitations(invitation_id,space_id,email) SELECT id,space_id,email FROM invitations WHERE digest=sqlc.arg('digest') AND invitations.email=sqlc.arg('email');

-- name: CaseDependency :one
SELECT m.attributes FROM source_metadata m WHERE m.source_id=sqlc.arg('source_id') AND m.cursor=sqlc.arg('cursor');

-- name: AccountMemberships :many
SELECT m.space_id,g.id FROM members m
JOIN spaces p ON p.id=m.space_id AND p.status=1
JOIN library_member_grants g ON g.space_id=m.space_id AND g.email=m.email
WHERE m.email=sqlc.arg('email') ORDER BY m.space_id;
