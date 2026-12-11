-- Transactional outbox for transactional email. Email obligations are written
-- here in the SAME transaction as the business row they belong to (e.g. a
-- tenant invite), then a worker claims rows, delivers them over SMTP, and
-- retries with exponential backoff before dead-lettering. Nothing that was
-- committed can be lost to a transient SMTP failure.
CREATE TABLE IF NOT EXISTS email_outbox (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    to_addr TEXT NOT NULL,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    kind TEXT NOT NULL,
    ref_id UUID,
    status TEXT NOT NULL DEFAULT 'pending',
    attempts INT NOT NULL DEFAULT 0,
    last_error TEXT,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- The worker only ever looks at due pending rows.
CREATE INDEX IF NOT EXISTS email_outbox_next_attempt_idx
    ON email_outbox (next_attempt_at)
    WHERE status = 'pending';

-- Admin visibility into stuck mail.
CREATE INDEX IF NOT EXISTS email_outbox_status_idx
    ON email_outbox (status, updated_at DESC);
