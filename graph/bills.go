package graph

import (
	"time"

	"github.com/clinicmanager/graph/model"
	paymentdb "github.com/clinicmanager/services/payment/db"
)

// toBillModel maps a stored bill to its GraphQL shape.
func toBillModel(b *paymentdb.BunPaymentBill) *model.PaymentBill {
	if b == nil {
		return nil
	}
	out := &model.PaymentBill{
		ID:            b.ID,
		PatientID:     b.PatientID,
		AppointmentID: b.AppointmentID,
		Description:   b.Description,
		AmountCents:   b.AmountCents,
		PaidCents:     b.PaidCents,
		Status:        b.Status,
		PaymentMethod: b.PaymentMethod,
		CreatedAt:     b.CreatedAt.Format(time.RFC3339),
	}
	if b.PaidAt != nil {
		paid := b.PaidAt.Format(time.RFC3339)
		out.PaidAt = &paid
	}
	if b.ServiceDate != nil {
		service := b.ServiceDate.Format(time.RFC3339)
		out.ServiceDate = &service
	}
	return out
}
