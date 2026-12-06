-- Per-day slot capacity carried on the weekly branch hours (manual slot mode).
-- NULL falls back to booking_branch_slot_settings.slot_capacity.
ALTER TABLE booking_branch_hours ADD COLUMN IF NOT EXISTS slot_capacity INT CHECK (slot_capacity IS NULL OR slot_capacity > 0);
