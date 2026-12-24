DELETE FROM email_actions WHERE purpose = 'verify';
ALTER TABLE accounts DROP COLUMN verified;
