package billing_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/admin"
	"github.com/TajAlasfiyaa/markaz/internal/billing"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
)

func TestSubscriptionPayment(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	accounts := account.NewStore(pool)
	adm := admin.NewStore(pool)
	fs := files.NewStore(pool, t.TempDir())
	store := billing.NewStore(pool, fs)

	root, err := accounts.CreateAdmin(ctx, "root@example.com", "a-very-long-password")
	if err != nil {
		t.Fatal(err)
	}
	center, err := accounts.Signup(ctx, account.SignupInput{
		CenterName: "مركز النور", OwnerPhone: "0912345678", Email: "nour@example.com", Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}

	// Prices are data the admin sets.
	if _, err := adm.SavePlan(ctx, 0, admin.PlanInput{Module: "auto_reply", Name: "", PriceSDG: "x", PeriodDays: 0}); err == nil {
		t.Fatal("bad plan accepted")
	}
	plan, err := adm.SavePlan(ctx, 0, admin.PlanInput{Module: "auto_reply", Name: "الرد الآلي", PriceSDG: "150000", PeriodDays: 30, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := adm.SavePlan(ctx, 0, admin.PlanInput{Module: "auto_reply", Name: "قديمة", PriceSDG: "1", PeriodDays: 30}); err != nil {
		t.Fatal(err)
	}
	if _, err := adm.SetAccounts(ctx, []admin.Account{{Label: "بنكك", AccountName: "مركز", AccountNumber: "123"}}); err != nil {
		t.Fatal(err)
	}

	o, err := store.Overview(ctx, center.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Plans) != 1 || o.Plans[0].PriceSDG != "150000" || len(o.Accounts) != 1 || len(o.Modules) != 3 || o.Modules[0].Until != nil {
		t.Fatalf("overview: %+v", o)
	}

	receipt := []byte("fake receipt image")
	var verr *validation.Error
	if _, err := store.Submit(ctx, center.TenantID, plan.ID, 0, "text/html", nil); !errors.As(err, &verr) ||
		verr.Fields["months"] == "" || verr.Fields["receipt"] == "" {
		t.Fatalf("bad payment: %v", err)
	}
	p, err := store.Submit(ctx, center.TenantID, plan.ID, 2, "image/jpeg", receipt)
	if err != nil {
		t.Fatal(err)
	}
	if p.AmountSDG != "300000" || p.Status != "pending" {
		t.Fatalf("payment: %+v", p)
	}
	if _, err := store.Submit(ctx, center.TenantID, plan.ID, 1, "image/jpeg", receipt); !errors.Is(err, billing.ErrPending) {
		t.Fatalf("second pending payment: %v", err)
	}

	pending, err := adm.Payments(ctx, "pending")
	if err != nil || len(pending) != 1 || pending[0].TenantName != "مركز النور" || pending[0].ReceiptFileID == 0 {
		t.Fatalf("pending payments: %+v %v", pending, err)
	}
	if _, _, err := fs.SubscriptionReceiptPath(ctx, pending[0].ReceiptFileID); err != nil {
		t.Fatalf("admin cannot open the receipt: %v", err)
	}

	before := time.Now()
	if err := adm.ApprovePayment(ctx, root.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := adm.ApprovePayment(ctx, root.ID, p.ID); !errors.Is(err, admin.ErrNotPending) {
		t.Fatalf("approve twice: %v", err)
	}
	o, _ = store.Overview(ctx, center.TenantID)
	until := o.Modules[0].Until
	if until == nil || until.Sub(before) < 59*24*time.Hour || until.Sub(before) > 61*24*time.Hour {
		t.Fatalf("two months of 30 days not granted: %v", until)
	}
	if o.Payments[0].Status != "approved" {
		t.Fatalf("history: %+v", o.Payments)
	}

	// A rejected payment needs a reason, and frees the center to pay again.
	p2, err := store.Submit(ctx, center.TenantID, plan.ID, 1, "application/pdf", []byte("pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := adm.RejectPayment(ctx, root.ID, p2.ID, " "); err == nil {
		t.Fatal("rejection without a reason accepted")
	}
	if err := adm.RejectPayment(ctx, root.ID, p2.ID, "المبلغ ما وصل"); err != nil {
		t.Fatal(err)
	}
	o, _ = store.Overview(ctx, center.TenantID)
	if o.Payments[0].Status != "rejected" || o.Payments[0].RejectReason != "المبلغ ما وصل" {
		t.Fatalf("rejected payment: %+v", o.Payments[0])
	}
	if !o.Modules[0].Until.Equal(*until) {
		t.Fatal("a rejected payment changed the subscription")
	}
	if _, err := store.Submit(ctx, center.TenantID, plan.ID, 1, "image/png", []byte("again")); err != nil {
		t.Fatalf("pay again after rejection: %v", err)
	}

	d, err := adm.Tenant(ctx, center.TenantID)
	if err != nil || len(d.Audit) != 2 || d.Audit[0].Action != "payment.reject" || d.Audit[1].Action != "payment.approve" {
		t.Fatalf("audit: %+v %v", d.Audit, err)
	}
}
