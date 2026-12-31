-- Create "todos" table
CREATE TABLE `todos` (
  `id` text NULL,
  `title` text NOT NULL DEFAULT '',
  `content` text NOT NULL DEFAULT '',
  `completed` integer NOT NULL DEFAULT 0,
  `status` integer NOT NULL DEFAULT 1,
  `created_at` text NOT NULL,
  `updated_at` text NOT NULL,
  PRIMARY KEY (`id`)
);
-- Create index "idx_todos_status" to table: "todos"
CREATE INDEX `idx_todos_status` ON `todos` (`status`);
-- Create index "idx_todos_title" to table: "todos"
CREATE INDEX `idx_todos_title` ON `todos` (`title`);
-- Create index "idx_todos_updated_at" to table: "todos"
CREATE INDEX `idx_todos_updated_at` ON `todos` (`updated_at`);
