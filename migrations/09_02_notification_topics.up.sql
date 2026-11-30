-- Notifications get a stable module/action taxonomy (e.g. booking.created)
-- so users can subscribe per topic instead of per free-form type.
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS module TEXT NOT NULL DEFAULT '';
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS action TEXT NOT NULL DEFAULT '';

-- Existing rows encoded the taxonomy in `type` ("appointment.created").
-- Backfill them so the topic filters work for historical entries too.
UPDATE notifications
SET module = CASE split_part(type, '.', 1)
                 WHEN 'appointment' THEN 'booking'
                 ELSE split_part(type, '.', 1)
             END,
    action = split_part(type, '.', 2)
WHERE module = '';

CREATE INDEX IF NOT EXISTS idx_notifications_topic
    ON notifications (tenant_id, recipient_id, module, action);

-- Per-user subscription preferences. `configured = false` means "never
-- touched the checklist", which is treated as "subscribed to every topic".
CREATE TABLE IF NOT EXISTS notification_preferences (
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    configured BOOLEAN NOT NULL DEFAULT false,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, user_id)
);

-- One row per enabled topic. An empty set with configured = true is the
-- user's "unsubscribe from everything" state.
CREATE TABLE IF NOT EXISTS notification_subscriptions (
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    module TEXT NOT NULL,
    action TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, user_id, module, action)
);
