DROP TABLE IF EXISTS notification_subscriptions;
DROP TABLE IF EXISTS notification_preferences;
DROP INDEX IF EXISTS idx_notifications_topic;
ALTER TABLE notifications DROP COLUMN IF EXISTS action;
ALTER TABLE notifications DROP COLUMN IF EXISTS module;
