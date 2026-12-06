ALTER TABLE booking_appointments DROP COLUMN IF EXISTS room_id;
DROP TABLE IF EXISTS booking_room_appointment_types;
DROP TABLE IF EXISTS booking_rooms;
DROP TABLE IF EXISTS booking_branch_slot_settings;
