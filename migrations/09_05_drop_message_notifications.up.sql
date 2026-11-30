-- Messages are delivered through the messaging SSE stream and the chat
-- badge, so they no longer belong in the notification inbox. Remove the
-- topic, any existing rows, and subscriptions that pointed at it.
DELETE FROM notifications WHERE module = 'messaging';
DELETE FROM notification_subscriptions WHERE module = 'messaging';
