-- Create "users" table
CREATE TABLE `users` (
  `id` text NULL,
  `display_name` text NOT NULL,
  `email` text NOT NULL,
  `phone` text NOT NULL DEFAULT '',
  `role` text NOT NULL,
  `created_at` text NOT NULL,
  PRIMARY KEY (`id`),
  CHECK (role IN ('viewer', 'operator', 'admin'))
);
-- Create index "users_email" to table: "users"
CREATE UNIQUE INDEX `users_email` ON `users` (`email`);
-- Create index "idx_users_created_at" to table: "users"
CREATE INDEX `idx_users_created_at` ON `users` (`created_at` DESC);
-- Create "orders" table
CREATE TABLE `orders` (
  `id` text NULL,
  `user_id` text NOT NULL,
  `customer_email` text NOT NULL,
  `status` text NOT NULL,
  `total_cents` integer NOT NULL,
  `currency` text NOT NULL,
  `note` text NOT NULL DEFAULT '',
  `created_at` text NOT NULL,
  `updated_at` text NOT NULL,
  PRIMARY KEY (`id`),
  CONSTRAINT `0` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON UPDATE NO ACTION ON DELETE RESTRICT,
  CHECK (status IN ('PENDING', 'PAID', 'CANCELLED')),
  CHECK (total_cents > 0),
  CHECK (currency IN ('USD', 'CNY', 'EUR'))
);
-- Create index "idx_orders_user_id" to table: "orders"
CREATE INDEX `idx_orders_user_id` ON `orders` (`user_id`);
-- Create index "idx_orders_status_created_at" to table: "orders"
CREATE INDEX `idx_orders_status_created_at` ON `orders` (`status`, `created_at` DESC);
-- Create "order_items" table
CREATE TABLE `order_items` (
  `id` text NULL,
  `order_id` text NOT NULL,
  `sku_id` text NOT NULL,
  `sku_name` text NOT NULL,
  `quantity` integer NOT NULL,
  `unit_price_cents` integer NOT NULL,
  PRIMARY KEY (`id`),
  CONSTRAINT `0` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON UPDATE NO ACTION ON DELETE CASCADE,
  CHECK (quantity >= 1 AND quantity <= 99),
  CHECK (unit_price_cents > 0)
);
-- Create index "idx_order_items_order_id" to table: "order_items"
CREATE INDEX `idx_order_items_order_id` ON `order_items` (`order_id`);
