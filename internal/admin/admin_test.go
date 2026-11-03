package admin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/admin"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
)

func TestAdmin(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	accounts := account.NewStore(pool)
	store := admin.NewStore(pool)

	root, err := accounts.CreateAdmin(ctx, "root@example.com", "a-very-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.CreateAdmin(ctx, "x@example.com", "short"); err == nil {
		t.Fatal("short admin password accepted")
	}
	pending, err := accounts.Signup(ctx, account.SignupInput{
		CenterName: "مركز النور", OwnerPhone: "0912345678", Email: "nour@example.com", Password: "a-long-password",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	active, err := accounts.Signup(ctx, account.SignupInput{
		CenterName: "مركز الأمل", OwnerPhone: "0923456789", Email: "amal@example.com", Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}

	all, err := store.Tenants(ctx, "")
	if err != nil || len(all) != 2 || all[0].ID != pending.TenantID {
		t.Fatalf("all tenants, pending first: %+v %v", all, err)
	}
	if got, _ := store.Tenants(ctx, "pending"); len(got) != 1 || got[0].OwnerEmail != "nour@example.com" {
		t.Fatalf("pending filter: %+v", got)
	}
	// An active center with no subscription needs attention.
	if got, _ := store.Tenants(ctx, "expiring"); len(got) != 1 || got[0].ID != active.TenantID {
		t.Fatalf("expiring filter: %+v", got)
	}

	if err := store.SetStatus(ctx, root.ID, pending.TenantID, "deleted"); err == nil {
		t.Fatal("unknown status accepted")
	}
	if err := store.SetStatus(ctx, root.ID, 9999, account.TenantActive); !errors.Is(err, admin.ErrNotFound) {
		t.Fatalf("activate missing tenant: %v", err)
	}
	if err := store.SetStatus(ctx, root.ID, pending.TenantID, account.TenantActive); err != nil {
		t.Fatal(err)
	}

	// Two grants run back to back: the second starts where the first ends.
	first, err := store.Grant(ctx, root.ID, pending.TenantID, admin.ModuleAutoReply, 30)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Grant(ctx, root.ID, pending.TenantID, admin.ModuleAutoReply, 30)
	if err != nil {
		t.Fatal(err)
	}
	if !second.StartsAt.Equal(first.ExpiresAt) || second.ExpiresAt.Sub(first.StartsAt) != 60*24*time.Hour {
		t.Fatalf("grants: %+v then %+v", first, second)
	}
	if _, err := store.Grant(ctx, root.ID, pending.TenantID, "free_money", 30); err == nil {
		t.Fatal("unknown module accepted")
	}
	if _, err := store.Grant(ctx, root.ID, pending.TenantID, admin.ModuleAutoReply, 0); err == nil {
		t.Fatal("zero days accepted")
	}

	phone, err := store.SetOwnerPhone(ctx, root.ID, pending.TenantID, "0999 888 777")
	if err != nil || phone != "249999888777" {
		t.Fatalf("owner phone: %q %v", phone, err)
	}

	d, err := store.Tenant(ctx, pending.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != account.TenantActive || len(d.Entitlements) != 2 || d.AutoReplyUntil == nil ||
		!d.AutoReplyUntil.Equal(second.ExpiresAt) || d.OwnerPhone != "249999888777" {
		t.Fatalf("detail: %+v", d)
	}
	if len(d.Audit) != 4 || d.Audit[0].Action != "tenant.owner_phone" || d.Audit[0].Actor != "root@example.com" {
		t.Fatalf("audit: %+v", d.Audit)
	}
	if got, _ := store.Tenants(ctx, "expiring"); len(got) != 1 || got[0].ID != active.TenantID {
		t.Fatalf("subscribed center still expiring: %+v", got)
	}
}
