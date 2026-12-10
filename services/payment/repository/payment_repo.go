package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/clinicmanager/services/payment/db"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type PaymentRepository interface {
	FindWallet(ctx context.Context, tenantID, branchID, patientID string) (*db.BunPaymentWallet, error)
	CreateWallet(ctx context.Context, wallet *db.BunPaymentWallet) error
	WalletBalanceCents(ctx context.Context, walletID string) (int64, error)
	HeldCents(ctx context.Context, walletID string) (int64, error)
	CreateHold(ctx context.Context, hold *db.BunPaymentHold) error
	CaptureHold(ctx context.Context, appointmentID string) (*db.BunPaymentHold, error)
	ReleaseHold(ctx context.Context, appointmentID string) error
	InsertLedgerEntry(ctx context.Context, entry *db.BunPaymentLedger) error
	FindConsumptionByAppointment(ctx context.Context, appointmentID string) (*db.BunPaymentLedger, error)
	CreateTopUp(ctx context.Context, topUp *db.BunPaymentTopUp) error
	SetTopUpSession(ctx context.Context, id, sessionID, checkoutURL string) error
	FindTopUpByProviderSession(ctx context.Context, providerSessionID string) (*db.BunPaymentTopUp, error)
	MarkTopUpPaid(ctx context.Context, id string) (*db.BunPaymentTopUp, error)
	MarkTopUpFailed(ctx context.Context, id string) (*db.BunPaymentTopUp, error)
	ListPendingTopUps(ctx context.Context, walletID string) ([]*db.BunPaymentTopUp, error)
	ListLedger(ctx context.Context, walletID string, limit int) ([]*db.BunPaymentLedger, error)
	InsertBill(ctx context.Context, bill *db.BunPaymentBill) error
	FindBillByAppointment(ctx context.Context, appointmentID string) (*db.BunPaymentBill, error)
	FindBillByID(ctx context.Context, id string) (*db.BunPaymentBill, error)
	ListBillsByPatient(ctx context.Context, tenantID, branchID, patientID string, limit int) ([]*db.BunPaymentBill, error)
	ListBillsByBranch(ctx context.Context, tenantID, branchID, status string, limit int) ([]*db.BunPaymentBill, error)
	AppointmentServiceDates(ctx context.Context, tenantID, branchID string, ids []string) (map[string]time.Time, error)
	PatientNames(ctx context.Context, ids []string) (map[string]string, error)
	BillingSummary(ctx context.Context, tenantID, branchID string) (*db.BillingSummary, error)
	MarkBillPaid(ctx context.Context, id string, paidCents int, method string) (*db.BunPaymentBill, error)
	UpsertBranchService(ctx context.Context, svc *db.BunBranchService) (*db.BunBranchService, error)
	FindBranchService(ctx context.Context, branchID, appointmentTypeID string, disciplineID *string) (*db.BunBranchService, error)
	ListBranchServices(ctx context.Context, branchID string) ([]*db.BunBranchService, error)
	DeleteBranchService(ctx context.Context, tenantID, branchID, serviceID, reason, removedBy string) error
	GetBranchSettings(ctx context.Context, branchID string) (*db.BunBranchSetting, error)
	UpsertBranchSettings(ctx context.Context, settings *db.BunBranchSetting) (*db.BunBranchSetting, error)
}

type paymentRepository struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
}

func NewPaymentRepository(dbs *shareddb.DBSet) PaymentRepository {
	return &paymentRepository{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
	}
}

func (r *paymentRepository) FindWallet(ctx context.Context, tenantID, branchID, patientID string) (*db.BunPaymentWallet, error) {
	var w db.BunPaymentWallet
	err := r.tenantdb.NewSelect(ctx, &w).
		Where("tenant_id = ? AND branch_id = ? AND patient_id = ?", tenantID, branchID, patientID).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &w, nil
}

func (r *paymentRepository) CreateWallet(ctx context.Context, wallet *db.BunPaymentWallet) error {
	_, err := r.tenantdb.NewInsert(ctx, wallet).On("CONFLICT DO NOTHING").Exec(ctx)
	return err
}

func (r *paymentRepository) WalletBalanceCents(ctx context.Context, walletID string) (int64, error) {
	var entries []*db.BunPaymentLedger
	if err := r.tenantdb.NewSelect(ctx, &entries).
		Where("wallet_id = ?", walletID).
		Scan(ctx); err != nil {
		return 0, err
	}
	var sum int64
	for _, e := range entries {
		sum += int64(e.AmountCents)
	}
	return sum, nil
}

func (r *paymentRepository) HeldCents(ctx context.Context, walletID string) (int64, error) {
	var holds []*db.BunPaymentHold
	if err := r.tenantdb.NewSelect(ctx, &holds).
		Where("wallet_id = ? AND status = 'held'", walletID).
		Scan(ctx); err != nil {
		return 0, err
	}
	var sum int64
	for _, h := range holds {
		sum += int64(h.AmountCents)
	}
	return sum, nil
}

func (r *paymentRepository) CreateHold(ctx context.Context, hold *db.BunPaymentHold) error {
	_, err := r.tenantdb.NewInsert(ctx, hold).On("CONFLICT DO NOTHING").Exec(ctx)
	return err
}

func (r *paymentRepository) CaptureHold(ctx context.Context, appointmentID string) (*db.BunPaymentHold, error) {
	var h db.BunPaymentHold
	err := r.tenantdb.NewUpdate(ctx, &h).
		Set("status = 'captured'").
		Set("captured_at = NOW()").
		Where("appointment_id = ? AND status = 'held'", appointmentID).
		Returning("*").
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &h, nil
}

func (r *paymentRepository) ReleaseHold(ctx context.Context, appointmentID string) error {
	_, err := r.tenantdb.NewUpdate(ctx, (*db.BunPaymentHold)(nil)).
		Set("status = 'released'").
		Set("released_at = NOW()").
		Where("appointment_id = ? AND status = 'held'", appointmentID).
		Exec(ctx)
	return err
}

func (r *paymentRepository) InsertLedgerEntry(ctx context.Context, entry *db.BunPaymentLedger) error {
	_, err := r.tenantdb.NewInsert(ctx, entry).On("CONFLICT DO NOTHING").Exec(ctx)
	return err
}

func (r *paymentRepository) FindConsumptionByAppointment(ctx context.Context, appointmentID string) (*db.BunPaymentLedger, error) {
	var e db.BunPaymentLedger
	err := r.tenantdb.NewSelect(ctx, &e).
		Where("appointment_id = ? AND type = 'consumption'", appointmentID).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (r *paymentRepository) CreateTopUp(ctx context.Context, topUp *db.BunPaymentTopUp) error {
	_, err := r.tenantdb.NewInsert(ctx, topUp).Exec(ctx)
	return err
}

func (r *paymentRepository) SetTopUpSession(ctx context.Context, id, sessionID, checkoutURL string) error {
	_, err := r.tenantdb.NewUpdate(ctx, (*db.BunPaymentTopUp)(nil)).
		Set("provider_session_id = ?", sessionID).
		Set("checkout_url = ?", checkoutURL).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

func (r *paymentRepository) FindTopUpByProviderSession(ctx context.Context, providerSessionID string) (*db.BunPaymentTopUp, error) {
	var t db.BunPaymentTopUp
	err := r.tenantdb.NewSelect(ctx, &t).
		Where("provider_session_id = ?", providerSessionID).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *paymentRepository) MarkTopUpPaid(ctx context.Context, id string) (*db.BunPaymentTopUp, error) {
	var t db.BunPaymentTopUp
	_, err := r.tenantdb.NewUpdate(ctx, &t).
		Set("status = 'paid'").
		Set("paid_at = NOW()").
		Where("id = ? AND status = 'pending'", id).
		Returning("*").
		Exec(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *paymentRepository) MarkTopUpFailed(ctx context.Context, id string) (*db.BunPaymentTopUp, error) {
	var t db.BunPaymentTopUp
	_, err := r.tenantdb.NewUpdate(ctx, &t).
		Set("status = 'failed'").
		Where("id = ? AND status = 'pending'", id).
		Returning("*").
		Exec(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *paymentRepository) ListPendingTopUps(ctx context.Context, walletID string) ([]*db.BunPaymentTopUp, error) {
	var out []*db.BunPaymentTopUp
	err := r.tenantdb.NewSelect(ctx, &out).
		Where("wallet_id = ? AND status = 'pending'", walletID).
		Order("created_at DESC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *paymentRepository) ListLedger(ctx context.Context, walletID string, limit int) ([]*db.BunPaymentLedger, error) {
	var out []*db.BunPaymentLedger
	q := r.tenantdb.NewSelect(ctx, &out).
		Where("wallet_id = ?", walletID).
		Order("b.created_at DESC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *paymentRepository) InsertBill(ctx context.Context, bill *db.BunPaymentBill) error {
	_, err := r.tenantdb.NewInsert(ctx, bill).On("CONFLICT DO NOTHING").Exec(ctx)
	return err
}

func (r *paymentRepository) FindBillByAppointment(ctx context.Context, appointmentID string) (*db.BunPaymentBill, error) {
	var b db.BunPaymentBill
	err := r.tenantdb.NewSelect(ctx, &b).
		Where("appointment_id = ?", appointmentID).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *paymentRepository) FindBillByID(ctx context.Context, id string) (*db.BunPaymentBill, error) {
	var b db.BunPaymentBill
	err := r.tenantdb.NewSelect(ctx, &b).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *paymentRepository) ListBillsByPatient(ctx context.Context, tenantID, branchID, patientID string, limit int) ([]*db.BunPaymentBill, error) {
	var out []*db.BunPaymentBill
	q := r.tenantdb.NewSelect(ctx, &out).
		Where("tenant_id = ? AND branch_id = ? AND patient_id = ?", tenantID, branchID, patientID).
		Order("b.created_at DESC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *paymentRepository) ListBillsByBranch(ctx context.Context, tenantID, branchID, status string, limit int) ([]*db.BunPaymentBill, error) {
	var out []*db.BunPaymentBill
	q := r.tenantdb.NewSelect(ctx, &out).
		Where("tenant_id = ? AND branch_id = ?", tenantID, branchID).
		Order("created_at DESC")
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *paymentRepository) AppointmentServiceDates(ctx context.Context, tenantID, branchID string, ids []string) (map[string]time.Time, error) {
	out := make(map[string]time.Time)
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID      string    `bun:"id"`
		StartAt time.Time `bun:"start_at"`
	}
	err := r.tenantdb.NewSelect(ctx, &rows).
		TableExpr("booking_appointments").
		ColumnExpr("id, start_at").
		Where("tenant_id = ? AND branch_id = ?", tenantID, branchID).
		Where("id IN (?)", bun.In(ids)).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.StartAt
	}
	return out, nil
}

func (r *paymentRepository) PatientNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID        string `bun:"id"`
		FirstName string `bun:"first_name"`
		LastName  string `bun:"last_name"`
	}
	if err := r.tenantdb.Raw().NewSelect().
		ColumnExpr("id, first_name, last_name").
		TableExpr("patients").
		Where("id IN (?)", bun.In(ids)).
		Scan(ctx, &rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = strings.TrimSpace(row.FirstName + " " + row.LastName)
	}
	return out, nil
}

func (r *paymentRepository) BillingSummary(ctx context.Context, tenantID, branchID string) (*db.BillingSummary, error) {
	var row struct {
		OutstandingCents   int64 `bun:"outstanding_cents"`
		UnpaidCount        int64 `bun:"unpaid_count"`
		PaidCents          int64 `bun:"paid_cents"`
		PaidThisMonthCents int64 `bun:"paid_this_month_cents"`
		PaidPatientCount   int64 `bun:"paid_patient_count"`
	}
	if err := r.tenantdb.Raw().NewSelect().
		ColumnExpr("COALESCE(SUM(amount_centavos - paid_centavos) FILTER (WHERE status = 'unpaid'), 0) AS outstanding_cents").
		ColumnExpr("COUNT(*) FILTER (WHERE status = 'unpaid') AS unpaid_count").
		ColumnExpr("COALESCE(SUM(paid_centavos) FILTER (WHERE status = 'paid'), 0) AS paid_cents").
		ColumnExpr("COALESCE(SUM(paid_centavos) FILTER (WHERE status = 'paid' AND paid_at >= date_trunc('month', NOW())), 0) AS paid_this_month_cents").
		ColumnExpr("COUNT(DISTINCT patient_id) FILTER (WHERE status = 'paid') AS paid_patient_count").
		TableExpr("payment_bills").
		Where("tenant_id = ? AND branch_id = ?", tenantID, branchID).
		Scan(ctx, &row); err != nil {
		return nil, err
	}
	return &db.BillingSummary{
		OutstandingCents:   row.OutstandingCents,
		UnpaidCount:        row.UnpaidCount,
		PaidCents:          row.PaidCents,
		PaidThisMonthCents: row.PaidThisMonthCents,
		PaidPatientCount:   row.PaidPatientCount,
	}, nil
}

func (r *paymentRepository) MarkBillPaid(ctx context.Context, id string, paidCents int, method string) (*db.BunPaymentBill, error) {
	now := time.Now()
	var b db.BunPaymentBill
	err := r.tenantdb.NewUpdate(ctx, &b).
		Set("paid_centavos = ?", paidCents).
		Set("status = 'paid'").
		Set("payment_method = ?", method).
		Set("paid_at = ?", now).
		Where("id = ? AND status = 'unpaid'", id).
		Returning("*").
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *paymentRepository) UpsertBranchService(ctx context.Context, svc *db.BunBranchService) (*db.BunBranchService, error) {
	query := r.tenantdb.NewInsert(ctx, svc)
	if svc.DisciplineID == nil {
		query.On("CONFLICT (branch_id, appointment_type_id) WHERE discipline_id IS NULL DO UPDATE")
	} else {
		query.On("CONFLICT (branch_id, appointment_type_id, discipline_id) WHERE discipline_id IS NOT NULL DO UPDATE")
	}
	var updated db.BunBranchService
	_, err := query.
		Set("price_centavos = EXCLUDED.price_centavos").
		Set("is_offered = EXCLUDED.is_offered").
		Set("updated_at = NOW()").
		Returning("*").
		Exec(ctx, &updated)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (r *paymentRepository) FindBranchService(ctx context.Context, branchID, appointmentTypeID string, disciplineID *string) (*db.BunBranchService, error) {
	var s db.BunBranchService
	query := r.tenantdb.NewSelect(ctx, &s).
		Where("branch_id = ? AND appointment_type_id = ?", branchID, appointmentTypeID)
	if disciplineID == nil {
		query.Where("discipline_id IS NULL")
	} else {
		query.Where("discipline_id = ?", *disciplineID)
	}
	err := query.Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *paymentRepository) ListBranchServices(ctx context.Context, branchID string) ([]*db.BunBranchService, error) {
	var out []*db.BunBranchService
	err := r.tenantdb.NewSelect(ctx, &out).
		Where("branch_id = ?", branchID).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *paymentRepository) DeleteBranchService(ctx context.Context, tenantID, branchID, serviceID, reason, removedBy string) error {
	tx, err := r.branchdb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	txDB := r.branchdb.WithTx(tx)

	service := new(db.BunBranchService)
	err = txDB.NewSelect(ctx, service).
		Where("tenant_id = ? AND branch_id = ? AND id = ?", tenantID, branchID, serviceID).
		For("UPDATE").
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("service not found in this branch")
		}
		return err
	}

	removal := &db.BunBranchServiceRemoval{
		ID:                uuid.NewString(),
		TenantID:          service.TenantID,
		BranchID:          service.BranchID,
		RemovedServiceID:  service.ID,
		AppointmentTypeID: service.AppointmentTypeID,
		DisciplineID:      service.DisciplineID,
		PriceCents:        service.PriceCents,
		IsOffered:         service.IsOffered,
		Reason:            reason,
		RemovedBy:         removedBy,
		RemovedAt:         time.Now().UTC(),
	}
	if _, err := txDB.NewInsert(ctx, removal).Exec(ctx); err != nil {
		return err
	}
	result, err := txDB.NewDelete(ctx, (*db.BunBranchService)(nil)).
		Where("tenant_id = ? AND branch_id = ? AND id = ?", tenantID, branchID, serviceID).
		Exec(ctx)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected != 1 {
		return fmt.Errorf("service not found in this branch")
	}
	return tx.Commit()
}

func (r *paymentRepository) GetBranchSettings(ctx context.Context, branchID string) (*db.BunBranchSetting, error) {
	var s db.BunBranchSetting
	err := r.tenantdb.NewSelect(ctx, &s).
		Where("branch_id = ?", branchID).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *paymentRepository) UpsertBranchSettings(ctx context.Context, settings *db.BunBranchSetting) (*db.BunBranchSetting, error) {
	_, err := r.tenantdb.NewInsert(ctx, settings).
		On("CONFLICT (branch_id) DO UPDATE").
		Set("payment_mode = EXCLUDED.payment_mode").
		Set("tenant_id = EXCLUDED.tenant_id").
		Set("updated_at = NOW()").
		Returning("*").
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return settings, nil
}
