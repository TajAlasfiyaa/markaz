package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

type fakeAlertSender struct {
	err    error
	toJIDs []string
	texts  []string
}

func (f *fakeAlertSender) SendText(_ context.Context, _ int64, toJID, text string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.toJIDs = append(f.toJIDs, toJID)
	f.texts = append(f.texts, text)
	return "msg-1", nil
}

func TestAlertWorker(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	u, err := account.NewStore(pool).Signup(ctx, account.SignupInput{
		CenterName: "مركز", OwnerPhone: "0912345678", Email: "alert@example.com", Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	d, err := wa.NewDeviceStore(pool).Create(ctx, u.TenantID, wa.RoleRegistration)
	if err != nil {
		t.Fatal(err)
	}

	sender := &fakeAlertSender{err: wa.ErrNotConnected}
	w := &AlertWorker{deps: Deps{Pool: pool, Sender: sender}}
	job := &river.Job[AlertArgs]{
		JobRow: &rivertype.JobRow{},
		Args: AlertArgs{
			TenantID:  u.TenantID,
			DeviceID:  d.ID,
			AlertKind: "new_registration",
			Phone:     "249912345678",
			Text:      "طلب تسجيل جديد",
		},
	}

	// Offline device errors so River retries and records no sent notification.
	if err := w.Work(ctx, job); !errors.Is(err, wa.ErrNotConnected) {
		t.Fatalf("offline alert: got %v, want ErrNotConnected", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE tenant_id = $1`, u.TenantID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("notifications recorded on failed send: %d", count)
	}

	// Online device sends to phone@s.whatsapp.net and logs the notification.
	sender.err = nil
	if err := w.Work(ctx, job); err != nil {
		t.Fatal(err)
	}
	if len(sender.toJIDs) != 1 || sender.toJIDs[0] != "249912345678@s.whatsapp.net" {
		t.Fatalf("sent JIDs = %v", sender.toJIDs)
	}
	var kind, target string
	if err := pool.QueryRow(ctx,
		`SELECT kind, target FROM notifications WHERE tenant_id = $1 AND sent_at IS NOT NULL`, u.TenantID).
		Scan(&kind, &target); err != nil {
		t.Fatal(err)
	}
	if kind != "new_registration" || target != "249912345678" {
		t.Fatalf("notification row = (%q, %q)", kind, target)
	}
}
