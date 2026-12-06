-- Bills raised when a session is completed. Each completed appointment with a
-- priced service creates one bill; unpaid bills are settled from the patient's
-- credit wallet.
CREATE TABLE IF NOT EXISTS payment_bills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    branch_id UUID NOT NULL,
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    appointment_id UUID REFERENCES booking_appointments(id) ON DELETE SET NULL,
    description TEXT NOT NULL DEFAULT '',
    amount_centavos INTEGER NOT NULL CHECK (amount_centavos >= 0),
    paid_centavos INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'unpaid',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    paid_at TIMESTAMPTZ
);

-- One bill per appointment; retried completions stay idempotent.
CREATE UNIQUE INDEX IF NOT EXISTS payment_bills_one_per_appointment
    ON payment_bills (appointment_id) WHERE appointment_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS payment_bills_patient_created_idx
    ON payment_bills (patient_id, created_at DESC);
