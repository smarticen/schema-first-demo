-- name: RegisterAccount :execresult
INSERT OR IGNORE INTO accounts(email,name,verifier) VALUES(?,?,?);
