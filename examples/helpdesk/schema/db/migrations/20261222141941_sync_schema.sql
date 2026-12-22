-- Create "tickets" table
CREATE TABLE `tickets` (
  `id` text NULL,
  `title` text NOT NULL,
  `description` text NOT NULL,
  `reporter_email` text NOT NULL,
  `priority` text NOT NULL,
  `status` text NOT NULL,
  `created_at` text NOT NULL,
  `updated_at` text NOT NULL,
  PRIMARY KEY (`id`),
  CHECK (priority IN ('LOW', 'MEDIUM', 'HIGH', 'URGENT')),
  CHECK (status IN ('OPEN', 'IN_PROGRESS', 'RESOLVED', 'CLOSED'))
);
-- Create index "idx_tickets_status_created_at" to table: "tickets"
CREATE INDEX `idx_tickets_status_created_at` ON `tickets` (`status`, `created_at` DESC);
-- Create "ticket_comments" table
CREATE TABLE `ticket_comments` (
  `id` text NULL,
  `ticket_id` text NOT NULL,
  `author` text NOT NULL,
  `body` text NOT NULL,
  `created_at` text NOT NULL,
  PRIMARY KEY (`id`),
  CONSTRAINT `0` FOREIGN KEY (`ticket_id`) REFERENCES `tickets` (`id`) ON UPDATE NO ACTION ON DELETE CASCADE
);
-- Create index "idx_ticket_comments_ticket_id" to table: "ticket_comments"
CREATE INDEX `idx_ticket_comments_ticket_id` ON `ticket_comments` (`ticket_id`);
