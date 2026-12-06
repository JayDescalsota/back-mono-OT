-- How a bill was settled: 'credit' (wallet deduction) or 'cash' (counter
-- payment). Empty until the bill is paid.
ALTER TABLE payment_bills
    ADD COLUMN IF NOT EXISTS payment_method TEXT NOT NULL DEFAULT '';
