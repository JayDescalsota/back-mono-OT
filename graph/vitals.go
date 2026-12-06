package graph

import (
	"time"

	"github.com/clinicmanager/graph/model"
	db1 "github.com/clinicmanager/services/patient/db"
)

// toVitalModel maps a stored vital reading to its GraphQL shape.
func toVitalModel(v *db1.BunPatientVital) *model.PatientVital {
	if v == nil {
		return nil
	}
	out := &model.PatientVital{
		ID:         v.ID,
		PatientID:  v.PatientID,
		Type:       v.Type,
		Value:      v.Value,
		Unit:       v.Unit,
		RecordedAt: v.RecordedAt.Format(time.RFC3339),
	}
	if v.UpdatedAt != nil {
		updated := v.UpdatedAt.Format(time.RFC3339)
		out.UpdatedAt = &updated
	}
	if v.UpdatedBy != nil {
		out.UpdatedBy = v.UpdatedBy
	}
	return out
}
