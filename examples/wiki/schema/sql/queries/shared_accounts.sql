-- name: GetCredentials :one
SELECT email,name,verifier FROM accounts WHERE email=sqlc.arg('email');

-- name: CreateSession :exec
INSERT INTO sessions(digest,email,expires) VALUES(sqlc.arg('digest'),sqlc.arg('email'),unixepoch()+604800);

-- name: GetSessionAccount :one
SELECT a.email,a.name FROM accounts a JOIN sessions s ON a.email=s.email WHERE s.digest=sqlc.arg('digest') AND s.expires>unixepoch();

-- name: EndSession :exec
DELETE FROM sessions WHERE digest=sqlc.arg('digest') OR expires<=unixepoch();

-- name: ChangeVerifier :execresult
UPDATE accounts SET verifier=sqlc.arg('verifier') WHERE email=sqlc.arg('email') AND verifier=sqlc.arg('current_verifier');

-- name: ClearEmailActions :exec
DELETE FROM email_actions WHERE email=sqlc.arg('email');

-- name: RevokeSessions :exec
DELETE FROM sessions WHERE email=sqlc.arg('email');
