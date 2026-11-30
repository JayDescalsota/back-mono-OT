-- Templates are scoped to the branch service they are used for. The service
-- catalog stays global; only the chosen type/discipline IDs are stored so a
-- template keeps its meaning even if the branch stops offering the service.
ALTER TABLE template_definitions
    ADD COLUMN appointment_type_id UUID REFERENCES booking_appointment_types(id) ON DELETE SET NULL,
    ADD COLUMN discipline_id UUID REFERENCES booking_disciplines(id) ON DELETE SET NULL;

CREATE INDEX template_definitions_service_idx
    ON template_definitions (tenant_id, branch_id, appointment_type_id, discipline_id);
