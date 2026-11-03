package wa_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

func TestDeviceStore(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	accounts := account.NewStore(pool)
	devices := wa.NewDeviceStore(pool)

	signup := func(email string) int64 {
		u, err := accounts.Signup(ctx, account.SignupInput{CenterName: "c", OwnerPhone: "1", Email: email, Password: "a-long-password"}, true)
		if err != nil {
			t.Fatal(err)
		}
		return u.TenantID
	}
	tenantA, tenantB := signup("a@example.com"), signup("b@example.com")

	d, err := devices.Create(ctx, tenantA, wa.RoleRegistration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := devices.Get(ctx, tenantB, d.ID); !errors.Is(err, wa.ErrDeviceNotFound) {
		t.Fatalf("other tenant read the device: %v", err)
	}

	t.Run("lease", func(t *testing.T) {
		ok, err := devices.AcquireLease(ctx, d.ID, "proc-1", time.Minute)
		if err != nil || !ok {
			t.Fatalf("first acquire: %v %v", ok, err)
		}
		if ok, _ := devices.AcquireLease(ctx, d.ID, "proc-2", time.Minute); ok {
			t.Fatal("second process took a live lease")
		}
		if ok, _ := devices.AcquireLease(ctx, d.ID, "proc-1", time.Minute); !ok {
			t.Fatal("owner could not renew")
		}
		if err := devices.ReleaseLease(ctx, d.ID, "proc-1"); err != nil {
			t.Fatal(err)
		}
		if ok, _ := devices.AcquireLease(ctx, d.ID, "proc-2", -time.Second); !ok {
			t.Fatal("released lease not free")
		}
		if ok, _ := devices.AcquireLease(ctx, d.ID, "proc-3", time.Minute); !ok {
			t.Fatal("expired lease not reclaimable")
		}
	})

	t.Run("paired devices are listed for startup", func(t *testing.T) {
		if err := devices.SetPaired(ctx, d.ID, "249912345678@s.whatsapp.net", 24*time.Hour); err != nil {
			t.Fatal(err)
		}
		got, err := devices.Get(ctx, tenantA, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != wa.StatusConnected || got.CooldownUntil == nil || time.Until(*got.CooldownUntil) < 23*time.Hour {
			t.Fatalf("paired device = %+v", got)
		}
		linked, err := devices.Linked(ctx)
		if err != nil || len(linked) != 1 {
			t.Fatalf("linked = %v, %v", linked, err)
		}
		if err := devices.SetStatus(ctx, d.ID, wa.StatusLoggedOut); err != nil {
			t.Fatal(err)
		}
		if linked, _ := devices.Linked(ctx); len(linked) != 0 {
			t.Fatalf("logged-out device still listed: %v", linked)
		}
	})

	t.Run("message logs", func(t *testing.T) {
		fresh, err := devices.MarkProcessed(ctx, d.ID, "MSG1")
		if err != nil || !fresh {
			t.Fatalf("first mark: %v %v", fresh, err)
		}
		if fresh, _ := devices.MarkProcessed(ctx, d.ID, "MSG1"); fresh {
			t.Fatal("same message processed twice")
		}
		if err := devices.RecordBotMessage(ctx, d.ID, "BOT1"); err != nil {
			t.Fatal(err)
		}
		if bot, _ := devices.IsBotMessage(ctx, d.ID, "BOT1"); !bot {
			t.Fatal("bot message not found")
		}
		if bot, _ := devices.IsBotMessage(ctx, d.ID, "STAFF1"); bot {
			t.Fatal("staff message taken for the bot's")
		}
		n, err := devices.PruneMessageLogs(ctx, -time.Second)
		if err != nil || n != 2 {
			t.Fatalf("pruned %d, %v", n, err)
		}
	})
}
