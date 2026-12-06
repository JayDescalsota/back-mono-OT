package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/clinicmanager/services/payment/db"
	"github.com/clinicmanager/services/payment/repository"
)

// billFakeRepo implements only the wallet/ledger/bill methods the billing
// flow touches; the embedded interface keeps the rest unimplemented.
type billFakeRepo struct {
	repository.PaymentRepository
	wallets map[string]*db.BunPaymentWallet
	bills   map[string]*db.BunPaymentBill
	ledger  []*db.BunPaymentLedger
	balance int64
	held    int64
}

func newBillFakeRepo() *billFakeRepo {
	return &billFakeRepo{
		wallets: map[string]*db.BunPaymentWallet{},
		bills:   map[string]*db.BunPaymentBill{},
	}
}

func (f *billFakeRepo) FindWallet(_ context.Context, tenantID, branchID, patientID string) (*db.BunPaymentWallet, error) {
	for _, w := range f.wallets {
		if w.TenantID == tenantID && w.BranchID == branchID && w.PatientID == patientID {
			return w, nil
		}
	}
	return nil, nil
}

func (f *billFakeRepo) CreateWallet(_ context.Context, wallet *db.BunPaymentWallet) error {
	f.wallets[wallet.ID] = wallet
	return nil
}

func (f *billFakeRepo) WalletBalanceCents(context.Context, string) (int64, error) {
	return f.balance, nil
}
func (f *billFakeRepo) HeldCents(context.Context, string) (int64, error) { return f.held, nil }

func (f *billFakeRepo) InsertLedgerEntry(_ context.Context, entry *db.BunPaymentLedger) error {
	f.ledger = append(f.ledger, entry)
	return nil
}

func (f *billFakeRepo) InsertBill(_ context.Context, bill *db.BunPaymentBill) error {
	for _, existing := range f.bills {
		if existing.AppointmentID != nil && bill.AppointmentID != nil && *existing.AppointmentID == *bill.AppointmentID {
			return nil
		}
	}
	f.bills[bill.ID] = bill
	return nil
}

func (f *billFakeRepo) FindBillByAppointment(_ context.Context, appointmentID string) (*db.BunPaymentBill, error) {
	for _, b := range f.bills {
		if b.AppointmentID != nil && *b.AppointmentID == appointmentID {
			return b, nil
		}
	}
	return nil, nil
}

func (f *billFakeRepo) FindBillByID(_ context.Context, id string) (*db.BunPaymentBill, error) {
	return f.bills[id], nil
}

func (f *billFakeRepo) ListBillsByPatient(context.Context, string, string, string, int) ([]*db.BunPaymentBill, error) {
	out := make([]*db.BunPaymentBill, 0, len(f.bills))
	for _, b := range f.bills {
		out = append(out, b)
	}
	return out, nil
}

func (f *billFakeRepo) MarkBillPaid(_ context.Context, id string, paidCents int, method string) (*db.BunPaymentBill, error) {
	bill, ok := f.bills[id]
	if !ok || bill.Status != "unpaid" {
		return nil, nil
	}
	now := time.Now()
	bill.Status = "paid"
	bill.PaidCents = paidCents
	bill.PaymentMethod = method
	bill.PaidAt = &now
	return bill, nil
}

func TestCreateBillForAppointmentIsIdempotent(t *testing.T) {
	repo := newBillFakeRepo()
	svc := &PaymentService{Repo: repo}
	ctx := context.Background()

	first, err := svc.CreateBillForAppointment(ctx, "t1", "b1", "p1", "a1", "Session — Therapy", 150000)
	if err != nil || first == nil {
		t.Fatalf("CreateBillForAppointment() = %v, %v; want a bill", first, err)
	}
	second, err := svc.CreateBillForAppointment(ctx, "t1", "b1", "p1", "a1", "Session — Therapy", 150000)
	if err != nil {
		t.Fatalf("CreateBillForAppointment() error = %v", err)
	}
	if second.ID != first.ID || len(repo.bills) != 1 {
		t.Fatalf("expected one bill, got %d (ids %s/%s)", len(repo.bills), first.ID, second.ID)
	}
}

func TestCreateBillSkipsUnpricedSessions(t *testing.T) {
	repo := newBillFakeRepo()
	svc := &PaymentService{Repo: repo}

	bill, err := svc.CreateBillForAppointment(context.Background(), "t1", "b1", "p1", "a1", "Session", 0)
	if err != nil || bill != nil || len(repo.bills) != 0 {
		t.Fatalf("expected no bill for a zero price, got %v, %v", bill, err)
	}
}

func TestPayBillWithCreditConsumesCreditsOnce(t *testing.T) {
	repo := newBillFakeRepo()
	repo.balance = 200000
	svc := &PaymentService{Repo: repo}
	ctx := context.Background()

	bill, err := svc.CreateBillForAppointment(ctx, "t1", "b1", "p1", "a1", "Session — Therapy", 150000)
	if err != nil {
		t.Fatalf("CreateBillForAppointment() error = %v", err)
	}
	paid, err := svc.PayBillWithCredit(ctx, "t1", "b1", bill.ID)
	if err != nil {
		t.Fatalf("PayBillWithCredit() error = %v", err)
	}
	if paid.Status != "paid" || paid.PaidCents != 150000 {
		t.Fatalf("bill = %+v, want paid 150000", paid)
	}
	if len(repo.ledger) != 1 || repo.ledger[0].AmountCents != -150000 {
		t.Fatalf("ledger = %+v, want one -150000 entry", repo.ledger)
	}

	// Paying again must not charge twice.
	if _, err := svc.PayBillWithCredit(ctx, "t1", "b1", bill.ID); err != nil {
		t.Fatalf("second PayBillWithCredit() error = %v", err)
	}
	if len(repo.ledger) != 1 {
		t.Fatalf("ledger has %d entries, want 1", len(repo.ledger))
	}
}

func TestPayBillWithCreditRejectsShortBalance(t *testing.T) {
	repo := newBillFakeRepo()
	repo.balance = 50000
	svc := &PaymentService{Repo: repo}
	ctx := context.Background()

	bill, err := svc.CreateBillForAppointment(ctx, "t1", "b1", "p1", "a1", "Session — Therapy", 150000)
	if err != nil {
		t.Fatalf("CreateBillForAppointment() error = %v", err)
	}
	_, err = svc.PayBillWithCredit(ctx, "t1", "b1", bill.ID)
	if err == nil || !strings.Contains(err.Error(), "insufficient credits") {
		t.Fatalf("PayBillWithCredit() error = %v, want insufficient credits", err)
	}
	if bill.Status != "unpaid" || len(repo.ledger) != 0 {
		t.Fatalf("bill = %+v, ledger = %+v; want unchanged", bill, repo.ledger)
	}
}

func TestPayBillWithCashLeavesCreditsUntouched(t *testing.T) {
	repo := newBillFakeRepo()
	repo.balance = 200000
	svc := &PaymentService{Repo: repo}
	ctx := context.Background()

	bill, err := svc.CreateBillForAppointment(ctx, "t1", "b1", "p1", "a1", "Session — Therapy", 150000)
	if err != nil {
		t.Fatalf("CreateBillForAppointment() error = %v", err)
	}
	paid, err := svc.PayBillWithCash(ctx, "t1", "b1", bill.ID)
	if err != nil {
		t.Fatalf("PayBillWithCash() error = %v", err)
	}
	if paid.Status != "paid" || paid.PaymentMethod != "cash" || paid.PaidCents != 150000 {
		t.Fatalf("bill = %+v, want paid by cash", paid)
	}
	if len(repo.ledger) != 0 {
		t.Fatalf("cash payment wrote %d ledger entries, want 0", len(repo.ledger))
	}
}
