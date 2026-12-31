-- Create index "idx_todos_active_created" to table: "todos"
CREATE INDEX `idx_todos_active_created` ON `todos` (`created_at` DESC, `id`) WHERE status = 1;
