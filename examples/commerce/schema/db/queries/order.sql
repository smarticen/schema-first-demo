-- name: InsertOrder :one
INSERT INTO orders (id, user_id, customer_email, status, total_cents, currency, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: InsertOrderItem :one
INSERT INTO order_items (id, order_id, sku_id, sku_name, quantity, unit_price_cents)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetOrderByID :one
SELECT * FROM orders WHERE id = ? LIMIT 1;

-- name: ListOrderItemsByOrderID :many
SELECT * FROM order_items WHERE order_id = ? ORDER BY id ASC;

-- name: ListOrderItemsByOrderIDs :many
SELECT * FROM order_items WHERE order_id IN (sqlc.slice('order_ids')) ORDER BY order_id ASC, id ASC;

-- name: ListOrders :many
SELECT * FROM orders ORDER BY created_at DESC LIMIT ? OFFSET ?;

-- name: ListOrdersByStatus :many
SELECT * FROM orders WHERE status = ? ORDER BY created_at DESC LIMIT ? OFFSET ?;

-- name: CountOrders :one
SELECT COUNT(*) FROM orders;

-- name: CountOrdersByStatus :one
SELECT COUNT(*) FROM orders WHERE status = ?;

-- name: UpdateOrderStatus :one
UPDATE orders SET status = ?, updated_at = ? WHERE id = ? RETURNING *;
