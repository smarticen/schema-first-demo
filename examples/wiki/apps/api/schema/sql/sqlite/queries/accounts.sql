-- name: RegisterAccount :execrows
INSERT OR IGNORE INTO accounts(email,name,verifier) VALUES(?,?,?);
