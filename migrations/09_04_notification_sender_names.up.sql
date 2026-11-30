-- Older direct-message notifications were rewritten to a neutral sentence
-- because the stored thread subject named the recipient, not the sender.
-- The sender is recoverable: it is the newest message in the thread at or
-- before the notification was created.
UPDATE notifications n
SET body = (
        SELECT 'New message from ' || name || '.'
        FROM (
            SELECT COALESCE(
                       NULLIF(BTRIM(up.first_name || ' ' || COALESCE(up.last_name, '')), ''),
                       NULLIF(BTRIM(pp.first_name || ' ' || COALESCE(pp.last_name, '')), '')
                   ) AS name
            FROM messaging_messages m
            LEFT JOIN user_profiles up ON up.user_id = m.sender_id
            LEFT JOIN patients pp ON pp.id = m.sender_id
            WHERE m.thread_id = n.entity_id
              AND m.created_at <= n.created_at
            ORDER BY m.created_at DESC
            LIMIT 1
        ) sender
        WHERE name IS NOT NULL
    ),
    updated_at = NOW()
WHERE n.entity_type = 'thread'
  AND n.body = 'You received a new message.'
  AND n.module = 'messaging'
  AND EXISTS (
        SELECT 1 FROM messaging_threads t
        WHERE t.id = n.entity_id AND LOWER(t.type) = 'direct'
  );
