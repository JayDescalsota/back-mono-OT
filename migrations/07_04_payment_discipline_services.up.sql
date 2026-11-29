ALTER TABLE payment_branch_services
    ADD COLUMN discipline_id UUID;

ALTER TABLE payment_branch_services
    DROP CONSTRAINT IF EXISTS payment_branch_services_branch_id_appointment_type_id_key;

CREATE UNIQUE INDEX payment_branch_services_branch_type_general_key
    ON payment_branch_services (branch_id, appointment_type_id)
    WHERE discipline_id IS NULL;

CREATE UNIQUE INDEX payment_branch_services_branch_type_discipline_key
    ON payment_branch_services (branch_id, appointment_type_id, discipline_id)
    WHERE discipline_id IS NOT NULL;

ALTER TABLE payment_branch_services
    ADD CONSTRAINT payment_branch_services_type_discipline_fk
    FOREIGN KEY (appointment_type_id, discipline_id)
    REFERENCES booking_appointment_type_disciplines (appointment_type_id, discipline_id);

INSERT INTO payment_branch_services (
    tenant_id,
    branch_id,
    appointment_type_id,
    discipline_id,
    price_centavos,
    is_offered
)
SELECT
    service.tenant_id,
    service.branch_id,
    service.appointment_type_id,
    link.discipline_id,
    service.price_centavos,
    service.is_offered
FROM payment_branch_services AS service
JOIN booking_appointment_types AS appointment_type
    ON appointment_type.id = service.appointment_type_id
   AND appointment_type.discipline_mode = 'required'
JOIN booking_appointment_type_disciplines AS link
    ON link.appointment_type_id = service.appointment_type_id
WHERE service.discipline_id IS NULL
ON CONFLICT DO NOTHING;

DELETE FROM payment_branch_services AS service
USING booking_appointment_types AS appointment_type
WHERE service.appointment_type_id = appointment_type.id
  AND appointment_type.discipline_mode = 'required'
  AND service.discipline_id IS NULL
  AND EXISTS (
      SELECT 1
      FROM booking_appointment_type_disciplines AS link
      WHERE link.appointment_type_id = service.appointment_type_id
  );
