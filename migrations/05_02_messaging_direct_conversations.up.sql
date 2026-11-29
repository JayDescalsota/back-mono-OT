ALTER TABLE messaging_threads ADD COLUMN direct_key TEXT;

WITH direct_pairs AS (
    SELECT
        t.id,
        t.tenant_id,
        MIN(p.participant_id::TEXT) AS participant_a,
        MAX(p.participant_id::TEXT) AS participant_b
    FROM messaging_threads AS t
    JOIN messaging_participants AS p
      ON p.thread_id = t.id
     AND p.is_active = true
    WHERE LOWER(t.type) = 'direct'
      AND t.is_active = true
    GROUP BY t.id, t.tenant_id
    HAVING COUNT(DISTINCT p.participant_id) = 2
),
last_messages AS (
    SELECT thread_id, MAX(created_at) AS created_at
    FROM messaging_messages
    WHERE is_active = true
    GROUP BY thread_id
),
ranked_threads AS (
    SELECT
        pairs.id,
        pairs.participant_a,
        pairs.participant_b,
        ROW_NUMBER() OVER (
            PARTITION BY pairs.tenant_id, pairs.participant_a, pairs.participant_b
            ORDER BY COALESCE(messages.created_at, t.created_at) DESC, t.id
        ) AS position
    FROM direct_pairs AS pairs
    JOIN messaging_threads AS t ON t.id = pairs.id
    LEFT JOIN last_messages AS messages ON messages.thread_id = t.id
)
UPDATE messaging_threads AS t
SET direct_key = ranked.participant_a || ':' || ranked.participant_b
FROM ranked_threads AS ranked
WHERE ranked.id = t.id
  AND ranked.position = 1;

CREATE UNIQUE INDEX messaging_threads_one_active_direct_conversation
    ON messaging_threads (tenant_id, direct_key)
    WHERE is_active = true AND direct_key IS NOT NULL;
