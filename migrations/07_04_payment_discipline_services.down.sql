DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM payment_branch_services
        WHERE discipline_id IS NOT NULL
        GROUP BY branch_id, appointment_type_id
        HAVING COUNT(DISTINCT price_centavos) > 1
            OR COUNT(DISTINCT is_offered) > 1
    ) THEN
        RAISE EXCEPTION 'Cannot remove discipline pricing while discipline prices differ';
    END IF;
END $$;

INSERT INTO payment_branch_services (
    id,
    tenant_id,
    branch_id,
    appointment_type_id,
    price_centavos,
    is_offered
)
SELECT DISTINCT ON (tenant_id, branch_id, appointment_type_id)
    gen_random_uuid(),
    tenant_id,
    branch_id,
    appointment_type_id,
    price_centavos,
    is_offered
FROM payment_branch_services
WHERE discipline_id IS NOT NULL
ORDER BY tenant_id, branch_id, appointment_type_id, id
ON CONFLICT (branch_id, appointment_type_id) WHERE discipline_id IS NULL
DO UPDATE SET
    price_centavos = EXCLUDED.price_centavos,
    is_offered = EXCLUDED.is_offered,
    updated_at = NOW();

DELETE FROM payment_branch_services WHERE discipline_id IS NOT NULL;

ALTER TABLE payment_branch_services
    DROP CONSTRAINT payment_branch_services_type_discipline_fk;

DROP INDEX payment_branch_services_branch_type_discipline_key;
DROP INDEX payment_branch_services_branch_type_general_key;

ALTER TABLE payment_branch_services
    DROP COLUMN discipline_id;

ALTER TABLE payment_branch_services
    ADD CONSTRAINT payment_branch_services_branch_id_appointment_type_id_key
    UNIQUE (branch_id, appointment_type_id);
