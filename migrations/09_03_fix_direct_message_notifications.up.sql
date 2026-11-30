-- Direct threads are titled "Chat with <recipient>", which older notifications
-- reused verbatim. That told the recipient the message arrived in a chat with
-- themselves. Rewrite the affected rows to a neutral sentence; new rows get
-- the sender's name from the resolver.
UPDATE notifications n
SET body = 'You received a new message.',
    updated_at = NOW()
FROM messaging_threads t
WHERE n.entity_type = 'thread'
  AND n.entity_id = t.id
  AND lower(t.type) = 'direct'
  AND n.body LIKE 'You received a new message in %';
