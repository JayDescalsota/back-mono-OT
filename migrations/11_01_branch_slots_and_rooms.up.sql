-- Branch slot settings + rooms (per branch).
-- Slot mode is all-or-nothing per branch: manual (slot_capacity, e.g. 4),
-- provider (capacity = available providers at that slot), room (capacity =
-- room.room_capacity). Rooms may be limited to appointment types.

CREATE TABLE IF NOT EXISTS booking_branch_slot_settings (
    branch_id UUID PRIMARY KEY REFERENCES tenant_branches(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL,
    slot_mode TEXT NOT NULL DEFAULT 'manual' CHECK (slot_mode IN ('manual', 'provider', 'room')),
    slot_capacity INT NOT NULL DEFAULT 4 CHECK (slot_capacity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS booking_rooms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    branch_id UUID NOT NULL REFERENCES tenant_branches(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    room_capacity INT NOT NULL DEFAULT 1 CHECK (room_capacity > 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ,
    UNIQUE (branch_id, name)
);

CREATE TABLE IF NOT EXISTS booking_room_appointment_types (
    room_id UUID NOT NULL REFERENCES booking_rooms(id) ON DELETE CASCADE,
    appointment_type_id UUID NOT NULL REFERENCES booking_appointment_types(id) ON DELETE CASCADE,
    PRIMARY KEY (room_id, appointment_type_id)
);

ALTER TABLE booking_appointments
    ADD COLUMN IF NOT EXISTS room_id UUID REFERENCES booking_rooms(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_booking_rooms_branch ON booking_rooms (branch_id, is_active);
CREATE INDEX IF NOT EXISTS idx_booking_appointments_room ON booking_appointments (room_id, start_at, end_at);
