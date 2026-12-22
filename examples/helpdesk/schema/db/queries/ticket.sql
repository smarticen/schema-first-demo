-- name: InsertTicket :one
INSERT INTO tickets (id, title, description, reporter_email, priority, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetTicketByID :one
SELECT * FROM tickets WHERE id = ? LIMIT 1;

-- name: ListTickets :many
SELECT * FROM tickets ORDER BY created_at DESC LIMIT ? OFFSET ?;

-- name: ListTicketsByStatus :many
SELECT * FROM tickets WHERE status = ? ORDER BY created_at DESC LIMIT ? OFFSET ?;

-- name: CountTickets :one
SELECT COUNT(*) FROM tickets;

-- name: CountTicketsByStatus :one
SELECT COUNT(*) FROM tickets WHERE status = ?;

-- name: UpdateTicketStatus :one
UPDATE tickets SET status = ?, updated_at = ? WHERE id = ? RETURNING *;

-- name: InsertComment :one
INSERT INTO ticket_comments (id, ticket_id, author, body, created_at)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: ListCommentsByTicketID :many
SELECT * FROM ticket_comments WHERE ticket_id = ? ORDER BY created_at ASC;

-- name: ListCommentsByTicketIDs :many
SELECT * FROM ticket_comments WHERE ticket_id IN (sqlc.slice('ticket_ids')) ORDER BY ticket_id ASC, created_at ASC;
