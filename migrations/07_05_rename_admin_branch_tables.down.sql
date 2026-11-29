ALTER TABLE admin_branch_settings
    RENAME CONSTRAINT admin_branch_settings_branch_id_fkey TO payment_branch_settings_branch_id_fkey;

ALTER TABLE admin_branch_settings
    RENAME CONSTRAINT admin_branch_settings_pkey TO payment_branch_settings_pkey;

ALTER TABLE admin_branch_settings RENAME TO payment_branch_settings;

ALTER INDEX admin_branch_services_branch_type_discipline_key
    RENAME TO payment_branch_services_branch_type_discipline_key;

ALTER INDEX admin_branch_services_branch_type_general_key
    RENAME TO payment_branch_services_branch_type_general_key;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT admin_branch_services_type_discipline_fk TO payment_branch_services_type_discipline_fk;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT admin_branch_services_appointment_type_id_fkey TO payment_branch_services_appointment_type_id_fkey;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT admin_branch_services_branch_id_fkey TO payment_branch_services_branch_id_fkey;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT admin_branch_services_pkey TO payment_branch_services_pkey;

ALTER TABLE admin_branch_services RENAME TO payment_branch_services;
