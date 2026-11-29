ALTER TABLE payment_branch_services RENAME TO admin_branch_services;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT payment_branch_services_pkey TO admin_branch_services_pkey;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT payment_branch_services_branch_id_fkey TO admin_branch_services_branch_id_fkey;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT payment_branch_services_appointment_type_id_fkey TO admin_branch_services_appointment_type_id_fkey;

ALTER TABLE admin_branch_services
    RENAME CONSTRAINT payment_branch_services_type_discipline_fk TO admin_branch_services_type_discipline_fk;

ALTER INDEX payment_branch_services_branch_type_general_key
    RENAME TO admin_branch_services_branch_type_general_key;

ALTER INDEX payment_branch_services_branch_type_discipline_key
    RENAME TO admin_branch_services_branch_type_discipline_key;

ALTER TABLE payment_branch_settings RENAME TO admin_branch_settings;

ALTER TABLE admin_branch_settings
    RENAME CONSTRAINT payment_branch_settings_pkey TO admin_branch_settings_pkey;

ALTER TABLE admin_branch_settings
    RENAME CONSTRAINT payment_branch_settings_branch_id_fkey TO admin_branch_settings_branch_id_fkey;
