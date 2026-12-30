-- name: RegisterAccount :execresult
INSERT INTO accounts(email,name,verifier) VALUES($1,$2,$3)
ON CONFLICT DO NOTHING;
