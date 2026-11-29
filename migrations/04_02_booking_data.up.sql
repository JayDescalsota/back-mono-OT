-- Seed Branch Hours (one row per weekday so the Branch settings editor and
-- slot generation both read a single, unambiguous window per day).
INSERT INTO booking_branch_hours (id, tenant_id, branch_id, recurrence_rule, open_time, close_time, effective_from, is_active, created_action)
VALUES
    -- Branch A1: Mon-Fri 08:00-17:00, Sat 08:00-12:00
    ('b0000000-0001-4000-8000-000000000101', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', 'FREQ=WEEKLY;BYDAY=MO', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000102', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', 'FREQ=WEEKLY;BYDAY=TU', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000103', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', 'FREQ=WEEKLY;BYDAY=WE', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000104', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', 'FREQ=WEEKLY;BYDAY=TH', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000105', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', 'FREQ=WEEKLY;BYDAY=FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000106', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', 'FREQ=WEEKLY;BYDAY=SA', '1970-01-01 08:00:00+00', '1970-01-01 12:00:00+00', NOW(), true, 'seed'),
    -- Branch A2: Mon-Fri 08:00-17:00
    ('b0000000-0001-4000-8000-000000000111', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', 'FREQ=WEEKLY;BYDAY=MO', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000112', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', 'FREQ=WEEKLY;BYDAY=TU', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000113', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', 'FREQ=WEEKLY;BYDAY=WE', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000114', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', 'FREQ=WEEKLY;BYDAY=TH', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000115', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', 'FREQ=WEEKLY;BYDAY=FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    -- Branch B1: Mon-Fri 09:00-18:00
    ('b0000000-0001-4000-8000-000000000121', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', 'FREQ=WEEKLY;BYDAY=MO', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000122', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', 'FREQ=WEEKLY;BYDAY=TU', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000123', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', 'FREQ=WEEKLY;BYDAY=WE', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000124', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', 'FREQ=WEEKLY;BYDAY=TH', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000125', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', 'FREQ=WEEKLY;BYDAY=FR', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', NOW(), true, 'seed'),
    -- Branch B2: Mon-Fri 09:00-17:00
    ('b0000000-0001-4000-8000-000000000131', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', 'FREQ=WEEKLY;BYDAY=MO', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000132', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', 'FREQ=WEEKLY;BYDAY=TU', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000133', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', 'FREQ=WEEKLY;BYDAY=WE', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000134', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', 'FREQ=WEEKLY;BYDAY=TH', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed'),
    ('b0000000-0001-4000-8000-000000000135', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', 'FREQ=WEEKLY;BYDAY=FR', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', NOW(), true, 'seed')
ON CONFLICT (id) DO NOTHING;

-- Seed Practitioner Branches (link users as practitioners to branches)
INSERT INTO booking_practitioner_branches (id, tenant_id, practitioner_id, branch_id, role, is_primary, is_active, joined_at, created_action)
VALUES
    -- user01 (therapist) assigned to Clinic A branches
    ('b0000000-0002-4000-8000-000000000001', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', 'b1b2c3d4-0001-4000-8000-000000000001', 'therapist', true, true, NOW(), 'seed'),
    ('b0000000-0002-4000-8000-000000000002', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', 'b1b2c3d4-0002-4000-8000-000000000002', 'therapist', false, true, NOW(), 'seed'),
    -- user02 (therapist) assigned to Clinic B branches
    ('b0000000-0002-4000-8000-000000000003', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000004', 'b1b2c3d4-0003-4000-8000-000000000003', 'therapist', true, true, NOW(), 'seed'),
    ('b0000000-0002-4000-8000-000000000004', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000004', 'b1b2c3d4-0004-4000-8000-000000000004', 'therapist', false, true, NOW(), 'seed')
ON CONFLICT (id) DO NOTHING;

-- Seed Practitioner Availability
INSERT INTO booking_practitioner_availabilities (id, tenant_id, practitioner_id, recurrence_rule, available_from, available_to, effective_from, status, is_active, created_action)
VALUES
    -- user01: Mon-Fri 08:00-17:00
    ('b0000000-0003-4000-8000-000000000001', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), 'ACTIVE', true, 'seed'),
    -- user02: Mon-Fri 09:00-18:00
    ('b0000000-0003-4000-8000-000000000002', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000004', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', NOW(), 'ACTIVE', true, 'seed')
ON CONFLICT (id) DO NOTHING;

-- Seed Schedule Templates
INSERT INTO booking_schedule_templates (id, tenant_id, branch_id, practitioner_id, recurrence_rule, start_time, end_time, slot_duration, buffer_duration, capacity, is_active, status, created_action)
VALUES
    -- Branch A1 - user01: Morning session (08:00-12:00)
    ('b0000000-0004-4000-8000-000000000001', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 12:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch A1 - user01: Afternoon session (13:00-17:00)
    ('b0000000-0004-4000-8000-000000000002', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 13:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch A2 - user01: Full day (08:00-17:00)
    ('b0000000-0004-4000-8000-000000000003', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000003', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch B1 - user02: Full day (09:00-18:00)
    ('b0000000-0004-4000-8000-000000000004', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000004', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch B2 - user02: Full day (09:00-17:00)
    ('b0000000-0004-4000-8000-000000000005', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', '00000000-0000-0000-0000-000000000004', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed')
ON CONFLICT (id) DO NOTHING;

-- Seed Appointment Slots (pre-generated slots for today)
INSERT INTO booking_appointment_slots (id, tenant_id, schedule_template_id, branch_id, practitioner_id, start_at, end_at, capacity, booked_count, status, generated_at, is_active, created_action)
VALUES
    -- Branch A1 - user01: 08:00-08:30 slot today
    ('b0000000-0005-4000-8000-000000000001', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A1 - user01: 08:30-09:00 slot today
    ('b0000000-0005-4000-8000-000000000002', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A1 - user01: 09:00-09:30 slot today
    ('b0000000-0005-4000-8000-000000000003', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A1 - user01: 09:30-10:00 slot today
    ('b0000000-0005-4000-8000-000000000004', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A1 - user01: 10:00-10:30 slot today
    ('b0000000-0005-4000-8000-000000000005', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours 30 minutes', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A1 - user01: 10:30-11:00 slot today
    ('b0000000-0005-4000-8000-000000000006', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '11 hours', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A2 - user01: 08:00-08:30 slot today
    ('b0000000-0005-4000-8000-000000000009', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000003', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A2 - user01: 08:30-09:00 slot today
    ('b0000000-0005-4000-8000-000000000010', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000003', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A2 - user01: 09:00-09:30 slot today
    ('b0000000-0005-4000-8000-000000000011', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000003', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A2 - user01: 09:30-10:00 slot today
    ('b0000000-0005-4000-8000-000000000012', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000003', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch B1 - user02: 09:00-09:30 slot today
    ('b0000000-0005-4000-8000-000000000007', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0004-4000-8000-000000000004', 'b1b2c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch B1 - user02: 09:30-10:00 slot today
    ('b0000000-0005-4000-8000-000000000008', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0004-4000-8000-000000000004', 'b1b2c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch B1 - user02: 10:00-10:30 slot today
    ('b0000000-0005-4000-8000-000000000013', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0004-4000-8000-000000000004', 'b1b2c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours 30 minutes', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch B2 - user02: 09:00-09:30 slot today
    ('b0000000-0005-4000-8000-000000000014', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0004-4000-8000-000000000005', 'b1b2c3d4-0004-4000-8000-000000000004', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch B2 - user02: 09:30-10:00 slot today
    ('b0000000-0005-4000-8000-000000000015', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0004-4000-8000-000000000005', 'b1b2c3d4-0004-4000-8000-000000000004', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', 1, 0, 'AVAILABLE', NOW(), true, 'seed')
ON CONFLICT (id) DO NOTHING;

-- Seed Appointments (booked slots)
INSERT INTO booking_appointments (id, tenant_id, appointment_slot_id, branch_id, patient_id, practitioner_id, start_at, end_at, status, notes, created_action)
VALUES
    -- Juan Dela Cruz with user01 @ Branch A1, 08:00-08:30
    ('b0000000-0006-4000-8000-000000000001', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0005-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', 'e1a1c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', 'CONFIRMED', 'Initial assessment for fine motor skills', 'seed'),
    -- Maria Santos with user01 @ Branch A1, 08:30-09:00
    ('b0000000-0006-4000-8000-000000000002', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0005-4000-8000-000000000002', 'b1b2c3d4-0001-4000-8000-000000000001', 'e1a1c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', 'CONFIRMED', 'Sensory integration therapy', 'seed'),
    -- Ana Reyes with user01 @ Branch A2, 08:00-08:30
    ('b0000000-0006-4000-8000-000000000005', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0005-4000-8000-000000000009', 'b1b2c3d4-0002-4000-8000-000000000002', 'e1a1c3d4-0004-4000-8000-000000000004', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', 'CONFIRMED', 'Speech therapy follow-up', 'seed'),
    -- Pedro Gonzales with user01 @ Branch A2, 08:30-09:00
    ('b0000000-0006-4000-8000-000000000006', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0005-4000-8000-000000000010', 'b1b2c3d4-0002-4000-8000-000000000002', 'e1a1c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', 'CONFIRMED', 'Fine motor skills assessment', 'seed'),
    -- Pedro Gonzales with user01 @ Branch A1, 09:00-09:30 (existing slot from original seed)
    ('b0000000-0006-4000-8000-000000000003', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0005-4000-8000-000000000003', 'b1b2c3d4-0001-4000-8000-000000000001', 'e1a1c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000003', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 'PENDING', 'Follow-up assessment', 'seed'),
    -- Carlos Jimenez with user02 @ Branch B1, 09:00-09:30
    ('b0000000-0006-4000-8000-000000000007', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0005-4000-8000-000000000007', 'b1b2c3d4-0003-4000-8000-000000000003', 'e1a1c3d4-0007-4000-8000-000000000007', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 'CONFIRMED', 'Initial evaluation', 'seed'),
    -- Jose Mercado with user02 @ Branch B1, 09:30-10:00
    ('b0000000-0006-4000-8000-000000000004', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0005-4000-8000-000000000008', 'b1b2c3d4-0003-4000-8000-000000000003', 'e1a1c3d4-0005-4000-8000-000000000005', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', 'CONFIRMED', 'Occupational therapy session', 'seed'),
    -- Luisa Villanueva with user02 @ Branch B2, 09:00-09:30
    ('b0000000-0006-4000-8000-000000000008', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0005-4000-8000-000000000014', 'b1b2c3d4-0004-4000-8000-000000000004', 'e1a1c3d4-0006-4000-8000-000000000006', '00000000-0000-0000-0000-000000000004', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 'CONFIRMED', 'Sensory integration therapy', 'seed')
ON CONFLICT (id) DO NOTHING;

-- Additional Practitioner Branches for Clinic A staff
INSERT INTO booking_practitioner_branches (id, tenant_id, practitioner_id, branch_id, role, is_primary, is_active, joined_at, created_action)
VALUES
    -- Maria Lopez (therapist) assigned to Clinic A branches
    ('b0000000-0002-4000-8000-000000000005', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000005', 'b1b2c3d4-0001-4000-8000-000000000001', 'therapist', true, true, NOW(), 'seed'),
    ('b0000000-0002-4000-8000-000000000006', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000005', 'b1b2c3d4-0002-4000-8000-000000000002', 'therapist', false, true, NOW(), 'seed'),
    -- Josefina Cruz (assistant_ot) assigned to Clinic A branches
    ('b0000000-0002-4000-8000-000000000007', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000006', 'b1b2c3d4-0001-4000-8000-000000000001', 'assistant_ot', true, true, NOW(), 'seed'),
    ('b0000000-0002-4000-8000-000000000008', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000006', 'b1b2c3d4-0002-4000-8000-000000000002', 'assistant_ot', false, true, NOW(), 'seed')
ON CONFLICT (id) DO NOTHING;

-- Additional Practitioner Branches for Clinic B staff
INSERT INTO booking_practitioner_branches (id, tenant_id, practitioner_id, branch_id, role, is_primary, is_active, joined_at, created_action)
VALUES
    -- Miguel Santos (therapist) assigned to Clinic B branches
    ('b0000000-0002-4000-8000-000000000009', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000010', 'b1b2c3d4-0003-4000-8000-000000000003', 'therapist', true, true, NOW(), 'seed'),
    ('b0000000-0002-4000-8000-000000000010', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000010', 'b1b2c3d4-0004-4000-8000-000000000004', 'therapist', false, true, NOW(), 'seed'),
    -- Patricia Gomez (assistant_ot) assigned to Clinic B branches
    ('b0000000-0002-4000-8000-000000000011', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000011', 'b1b2c3d4-0003-4000-8000-000000000003', 'assistant_ot', true, true, NOW(), 'seed'),
    ('b0000000-0002-4000-8000-000000000012', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000011', 'b1b2c3d4-0004-4000-8000-000000000004', 'assistant_ot', false, true, NOW(), 'seed')
ON CONFLICT (id) DO NOTHING;

-- Practitioner Availability for new practitioners
INSERT INTO booking_practitioner_availabilities (id, tenant_id, practitioner_id, recurrence_rule, available_from, available_to, effective_from, status, is_active, created_action)
VALUES
    -- Maria Lopez: Mon-Fri 08:00-17:00 (Clinic A)
    ('b0000000-0003-4000-8000-000000000003', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000005', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), 'ACTIVE', true, 'seed'),
    -- Josefina Cruz: Mon-Fri 08:00-17:00 (Clinic A)
    ('b0000000-0003-4000-8000-000000000004', 'a1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000006', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', NOW(), 'ACTIVE', true, 'seed'),
    -- Miguel Santos: Mon-Fri 09:00-18:00 (Clinic B)
    ('b0000000-0003-4000-8000-000000000005', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000010', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', NOW(), 'ACTIVE', true, 'seed'),
    -- Patricia Gomez: Mon-Fri 09:00-17:00 (Clinic B)
    ('b0000000-0003-4000-8000-000000000006', 'a1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000011', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', NOW(), 'ACTIVE', true, 'seed')
ON CONFLICT (id) DO NOTHING;

-- Schedule Templates for new practitioners
INSERT INTO booking_schedule_templates (id, tenant_id, branch_id, practitioner_id, recurrence_rule, start_time, end_time, slot_duration, buffer_duration, capacity, is_active, status, created_action)
VALUES
    -- Branch A1 - Maria Lopez: Full day (08:00-17:00)
    ('b0000000-0004-4000-8000-000000000006', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000005', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch A2 - Maria Lopez: Full day (08:00-17:00)
    ('b0000000-0004-4000-8000-000000000007', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000005', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch A1 - Josefina Cruz: Full day (08:00-17:00)
    ('b0000000-0004-4000-8000-000000000008', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000006', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch A2 - Josefina Cruz: Full day (08:00-17:00)
    ('b0000000-0004-4000-8000-000000000009', 'a1b2c3d4-0001-4000-8000-000000000001', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000006', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 08:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch B1 - Miguel Santos: Full day (09:00-18:00)
    ('b0000000-0004-4000-8000-000000000010', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000010', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 18:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch B2 - Miguel Santos: Full day (09:00-17:00)
    ('b0000000-0004-4000-8000-000000000011', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', '00000000-0000-0000-0000-000000000010', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch B1 - Patricia Gomez: Full day (09:00-17:00)
    ('b0000000-0004-4000-8000-000000000012', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000011', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed'),
    -- Branch B2 - Patricia Gomez: Full day (09:00-17:00)
    ('b0000000-0004-4000-8000-000000000013', 'a1b2c3d4-0002-4000-8000-000000000002', 'b1b2c3d4-0004-4000-8000-000000000004', '00000000-0000-0000-0000-000000000011', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', '1970-01-01 09:00:00+00', '1970-01-01 17:00:00+00', 30, 0, 1, true, 'ACTIVE', 'seed')
ON CONFLICT (id) DO NOTHING;

-- Additional Appointment Slots for new practitioners (today)
INSERT INTO booking_appointment_slots (id, tenant_id, schedule_template_id, branch_id, practitioner_id, start_at, end_at, capacity, booked_count, status, generated_at, is_active, created_action)
VALUES
    -- Branch A1 - Maria Lopez: 08:00-08:30
    ('b0000000-0005-4000-8000-000000000016', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000006', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000005', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours', DATE_TRUNC('day', NOW()) + INTERVAL '8 hours 30 minutes', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A1 - Maria Lopez: 10:00-10:30
    ('b0000000-0005-4000-8000-000000000017', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000006', 'b1b2c3d4-0001-4000-8000-000000000001', '00000000-0000-0000-0000-000000000005', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours 30 minutes', 1, 1, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch A2 - Maria Lopez: 09:00-09:30
    ('b0000000-0005-4000-8000-000000000018', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000007', 'b1b2c3d4-0002-4000-8000-000000000002', '00000000-0000-0000-0000-000000000005', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch B1 - Miguel Santos: 10:00-10:30
    ('b0000000-0005-4000-8000-000000000019', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0004-4000-8000-000000000010', 'b1b2c3d4-0003-4000-8000-000000000003', '00000000-0000-0000-0000-000000000010', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours 30 minutes', 1, 0, 'AVAILABLE', NOW(), true, 'seed'),
    -- Branch B2 - Miguel Santos: 10:00-10:30
    ('b0000000-0005-4000-8000-000000000020', 'a1b2c3d4-0002-4000-8000-000000000002', 'b0000000-0004-4000-8000-000000000011', 'b1b2c3d4-0004-4000-8000-000000000004', '00000000-0000-0000-0000-000000000010', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours', DATE_TRUNC('day', NOW()) + INTERVAL '10 hours 30 minutes', 1, 0, 'AVAILABLE', NOW(), true, 'seed')
ON CONFLICT (id) DO NOTHING;

-- Additional Appointments for new practitioners
INSERT INTO booking_appointments (id, tenant_id, appointment_slot_id, branch_id, patient_id, practitioner_id, start_at, end_at, status, notes, created_action)
VALUES
    -- Rosa Bautista with Maria Lopez @ Branch A2, 09:00-09:30 (slot doesn't exist yet, referencing a non-booked slot)
    ('b0000000-0006-4000-8000-000000000009', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0005-4000-8000-000000000018', 'b1b2c3d4-0002-4000-8000-000000000002', 'e1a1c3d4-0011-4000-8000-000000000011', '00000000-0000-0000-0000-000000000005', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours', DATE_TRUNC('day', NOW()) + INTERVAL '9 hours 30 minutes', 'PENDING', 'Initial evaluation with new therapist', 'seed')
ON CONFLICT (id) DO NOTHING;

-- Seed Schedule Exceptions (lunch break for Branch A1 templates)
INSERT INTO booking_schedule_exceptions (id, tenant_id, schedule_template_id, type, reason, start_at, end_at, status, is_active, created_action)
VALUES
    ('b0000000-0007-4000-8000-000000000001', 'a1b2c3d4-0001-4000-8000-000000000001', 'b0000000-0004-4000-8000-000000000001', 'LUNCH_BREAK', 'Staff lunch break', DATE_TRUNC('day', NOW()) + INTERVAL '12 hours', DATE_TRUNC('day', NOW()) + INTERVAL '13 hours', 'ACTIVE', true, 'seed')
ON CONFLICT (id) DO NOTHING;

-- Seed Appointment Types (booking taxonomy lookup)
INSERT INTO booking_appointment_types (code, name, attendees, typical_duration, scheduling_notes, discipline_mode, sort_order) VALUES
    ('initial_consultation', 'Initial Consultation / Intake', 'Parents/Caregivers only (or with child)', '30-45 mins', 'Good entry point for new users; can be offered as In-Person or Telehealth.', 'hidden', 10),
    ('assessment_evaluation', 'Assessment / Evaluation', 'Child + Therapist', '60-120 mins', 'Requires longer blocks, specialized rooms, and often a referral upload (especially in the Philippines, where clinics frequently require a Developmental Pediatrician''s referral before assessment).', 'hidden', 20),
    ('assessment_feedback', 'Assessment Feedback / Case Conference', 'Parents/Caregivers + Therapist', '30-45 mins', 'Booked after an evaluation to review results and treatment goals; works well via Telehealth.', 'hidden', 30),
    ('regular_therapy_session', 'Regular Therapy Session', 'Child + Therapist', '45-60 mins', 'The core recurring booking; must be tagged by Discipline (e.g. OT, Speech, PT, Behavioral/ABA, Play Therapy) and support recurring weekly slots.', 'required', 40),
    ('group_therapy', 'Group Therapy / Social Skills', 'Multiple Children + 1-2 Therapists', '60-90 mins', 'Requires multi-seat capacity limits (e.g. max 4-6 kids) rather than a 1-on-1 lock.', 'optional', 50),
    ('progress_review', 'Progress Review / Re-assessment', 'Child + Therapist (+ Parents)', '60 mins', 'Triggered every 3-6 months to update therapy goals or renew medical/insurance prescriptions.', 'hidden', 60)
ON CONFLICT (code) DO NOTHING;

-- Seed Therapy Disciplines (shared lookup; appointment types link to subsets)
INSERT INTO booking_disciplines (code, name, sort_order) VALUES
    ('occupational_therapy', 'Occupational Therapy (OT)', 10),
    ('speech_therapy', 'Speech Therapy', 20),
    ('physical_therapy', 'Physical Therapy (PT)', 30),
    ('behavioral_aba', 'Behavioral / ABA', 40),
    ('play_therapy', 'Play Therapy', 50)
ON CONFLICT (code) DO NOTHING;

-- Link disciplines to the appointment types that offer them
INSERT INTO booking_appointment_type_disciplines (appointment_type_id, discipline_id)
SELECT t.id, d.id
FROM booking_appointment_types t
CROSS JOIN booking_disciplines d
WHERE t.code IN ('regular_therapy_session', 'group_therapy')
ON CONFLICT DO NOTHING;


-- Tag the demo appointments with a catalog type/discipline so the assessment
-- list shows what each visit is for (the appointments insert runs before the
-- catalog seeds, so the links are applied here).
UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'regular_therapy_session'),
    discipline_id = (SELECT id FROM booking_disciplines WHERE code = 'occupational_therapy')
WHERE id = 'b0000000-0006-4000-8000-000000000001';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'regular_therapy_session'),
    discipline_id = (SELECT id FROM booking_disciplines WHERE code = 'speech_therapy')
WHERE id = 'b0000000-0006-4000-8000-000000000002';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'assessment_evaluation'),
    discipline_id = NULL
WHERE id = 'b0000000-0006-4000-8000-000000000003';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'progress_review'),
    discipline_id = NULL
WHERE id = 'b0000000-0006-4000-8000-000000000004';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'initial_consultation'),
    discipline_id = NULL
WHERE id = 'b0000000-0006-4000-8000-000000000005';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'regular_therapy_session'),
    discipline_id = (SELECT id FROM booking_disciplines WHERE code = 'physical_therapy')
WHERE id = 'b0000000-0006-4000-8000-000000000006';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'group_therapy'),
    discipline_id = (SELECT id FROM booking_disciplines WHERE code = 'behavioral_aba')
WHERE id = 'b0000000-0006-4000-8000-000000000007';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'assessment_feedback'),
    discipline_id = NULL
WHERE id = 'b0000000-0006-4000-8000-000000000008';

UPDATE booking_appointments SET
    appointment_type_id = (SELECT id FROM booking_appointment_types WHERE code = 'regular_therapy_session'),
    discipline_id = (SELECT id FROM booking_disciplines WHERE code = 'play_therapy')
WHERE id = 'b0000000-0006-4000-8000-000000000009';
