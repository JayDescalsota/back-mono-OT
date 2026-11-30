-- Appointment notifications were formatted in the server's zone (UTC),
-- which made a 1 AM Manila booking read as 5 PM the previous day. Rebuild the
-- affected copy in each branch's own timezone. New rows are formatted in Go
-- with the same rule, so this only fixes history.
UPDATE notifications n
SET body = CASE n.action
        WHEN 'created'     THEN 'A new appointment was booked for ' || w.text || '.'
        WHEN 'confirmed'   THEN 'The appointment on ' || w.text || ' is confirmed.'
        WHEN 'rescheduled' THEN 'The appointment moved to ' || w.text || '.'
        WHEN 'assigned'    THEN 'You were assigned an appointment on ' || w.text || '.'
        WHEN 'cancelled'   THEN CASE
                WHEN COALESCE(a.cancellation_reason, '') <> ''
                    THEN 'The appointment on ' || w.text || ' was cancelled: ' || a.cancellation_reason
                ELSE 'The appointment on ' || w.text || ' was cancelled.'
            END
        ELSE n.body
    END,
    updated_at = NOW()
FROM booking_appointments a
JOIN tenant_branches b ON b.id = a.branch_id
CROSS JOIN LATERAL (
    SELECT to_char(a.start_at AT TIME ZONE b.timezone, 'Dy, Mon FMDD YYYY FMHH12:MI AM') AS text
) w
WHERE n.entity_type = 'appointment'
  AND n.module = 'booking'
  AND n.entity_id = a.id;
