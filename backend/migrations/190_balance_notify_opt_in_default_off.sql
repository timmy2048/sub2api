-- Balance-low email is opt-in. The column used to default to true, so every
-- existing user looked enrolled. Turning the admin gate on later must not
-- start mailing people who never chose the reminder.
ALTER TABLE users ALTER COLUMN balance_notify_enabled SET DEFAULT false;
UPDATE users SET balance_notify_enabled = false WHERE balance_notify_enabled;
