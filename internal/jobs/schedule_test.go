package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/schedule"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

// fakeWhatsApp records group actions and sends.
type fakeWhatsApp struct {
	group   wa.Group
	offline bool
	log     []string
}

func (f *fakeWhatsApp) Group(context.Context, int64, string) (wa.Group, error) {
	if f.offline {
		return wa.Group{}, wa.ErrNotConnected
	}
	return f.group, nil
}

func (f *fakeWhatsApp) SetGroupClosed(_ context.Context, _ int64, _ string, closed bool) error {
	if closed {
		f.log = append(f.log, "close")
	} else {
		f.log = append(f.log, "open")
	}
	return nil
}

func (f *fakeWhatsApp) SendText(_ context.Context, _ int64, _, text string) (string, error) {
	f.log = append(f.log, "send:"+text)
	return "id", nil
}

func TestScheduledSend(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	u, err := account.NewStore(pool).Signup(ctx, account.SignupInput{
		CenterName: "مركز", OwnerPhone: "0912345678", Email: "a@example.com", Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	devices := wa.NewDeviceStore(pool)
	d, err := devices.Create(ctx, u.TenantID, wa.RoleRegistration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE devices SET jid = '249100000000:1@s.whatsapp.net' WHERE id = $1`, d.ID); err != nil {
		t.Fatal(err)
	}
	const group = "120363000000000000@g.us"
	if err := devices.SaveGroups(ctx, u.TenantID, d.ID, []wa.Group{{JID: group, Name: "تمهيدي", IsAdmin: true, CheckedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(time.FixedZone("CAT", 2*3600)).Format(time.DateOnly)
	course, err := catalog.NewStore(pool).CreateCourse(ctx, u.TenantID, catalog.CourseInput{Title: "بايثون", Price: "1", StartsOn: today})
	if err != nil {
		t.Fatal(err)
	}

	st := schedule.NewStore(pool)
	if _, err := st.AddMessage(ctx, u.TenantID, course.ID, schedule.MessageInput{TimeOfDay: "09:00", Body: "x"}); !errors.Is(err, schedule.ErrNoTarget) {
		t.Fatalf("message before picking a group: %v", err)
	}
	if err := st.SetTarget(ctx, u.TenantID, course.ID, d.ID, "999@g.us"); err == nil {
		t.Fatal("unknown group accepted")
	}
	if err := st.SetTarget(ctx, u.TenantID, course.ID, d.ID, group); err != nil {
		t.Fatal(err)
	}
	series, err := st.ApplyDefault(ctx, u.TenantID, course.ID)
	if err != nil || len(series) != 4 {
		t.Fatalf("default series: %d %v", len(series), err)
	}
	expectIn(t, series[3].Body, "https://wa.me/249100000000")
	if _, err := st.ApplyDefault(ctx, u.TenantID, course.ID); err == nil {
		t.Fatal("default series applied twice")
	}

	// Messages follow the start date.
	open := series[1] // day 0, 09:00, opens the group
	moved := time.Now().AddDate(0, 0, 3).In(time.FixedZone("CAT", 2*3600)).Format(time.DateOnly)
	if _, err := catalog.NewStore(pool).UpdateCourse(ctx, u.TenantID, course.ID, catalog.CourseInput{Title: "بايثون", Price: "1", StartsOn: moved}); err != nil {
		t.Fatal(err)
	}
	if err := st.Reschedule(ctx, u.TenantID, course.ID); err != nil {
		t.Fatal(err)
	}
	c, _ := st.Course(ctx, u.TenantID, course.ID)
	if got := c.Messages[1].SendAt.Sub(open.SendAt); got != 72*time.Hour {
		t.Fatalf("moving the start 3 days moved the message by %v", got)
	}

	// Make the opening message due now, then send it.
	if _, err := pool.Exec(ctx, `UPDATE scheduled_messages SET send_at = now() - interval '1 minute',
		grace_until = now() + interval '1 hour' WHERE id = $1`, open.ID); err != nil {
		t.Fatal(err)
	}
	due, err := st.DueIDs(ctx, time.Now())
	if err != nil || len(due) != 1 || due[0].ID != open.ID {
		t.Fatalf("due: %+v %v", due, err)
	}
	fake := &fakeWhatsApp{group: wa.Group{JID: group, IsAdmin: true, IsAnnounce: true}}
	w := &SendScheduledWorker{deps: Deps{Schedule: st, Groups: fake, Sender: fake}}
	job := &river.Job[SendScheduledArgs]{JobRow: &rivertype.JobRow{}, Args: SendScheduledArgs{MessageID: due[0].ID, SendAt: due[0].SendAt}}

	// Without the group_schedule subscription nothing goes out.
	if err := w.Work(ctx, job); err != nil {
		t.Fatal(err)
	}
	if status(t, st, u.TenantID, course.ID, open.ID) != schedule.StatusFailed || len(fake.log) != 0 {
		t.Fatalf("sent without a subscription: %v", fake.log)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO entitlements (tenant_id, module, starts_at, expires_at)
		VALUES ($1, 'group_schedule', now() - interval '1 day', now() + interval '30 days')`, u.TenantID); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := st.Resend(ctx, u.TenantID, open.ID, now); err != nil {
		t.Fatal(err)
	}
	job.Args = SendScheduledArgs{MessageID: open.ID, SendAt: reloadSendAt(t, st, u.TenantID, course.ID, open.ID)}

	// Offline: the job errors so River retries, and the message stays pending.
	fake.offline = true
	if err := w.Work(ctx, job); err == nil {
		t.Fatal("offline send did not ask for a retry")
	}
	if status(t, st, u.TenantID, course.ID, open.ID) != schedule.StatusPending {
		t.Fatal("offline send changed the status")
	}

	fake.offline = false
	if err := w.Work(ctx, job); err != nil {
		t.Fatal(err)
	}
	if status(t, st, u.TenantID, course.ID, open.ID) != schedule.StatusSent || len(fake.log) != 2 || fake.log[0] != "open" {
		t.Fatalf("send: %v", fake.log)
	}
	// A second run of the same job sends nothing more.
	if err := w.Work(ctx, job); err != nil || len(fake.log) != 2 {
		t.Fatalf("job ran twice: %v %v", fake.log, err)
	}

	// Past the grace window a message is missed, never sent late.
	closeMsg := series[2]
	if _, err := pool.Exec(ctx, `UPDATE scheduled_messages SET send_at = now() - interval '3 hours',
		grace_until = now() - interval '1 hour' WHERE id = $1`, closeMsg.ID); err != nil {
		t.Fatal(err)
	}
	late := &river.Job[SendScheduledArgs]{JobRow: &rivertype.JobRow{}, Args: SendScheduledArgs{
		MessageID: closeMsg.ID, SendAt: reloadSendAt(t, st, u.TenantID, course.ID, closeMsg.ID)}}
	if err := w.Work(ctx, late); err != nil {
		t.Fatal(err)
	}
	if status(t, st, u.TenantID, course.ID, closeMsg.ID) != schedule.StatusMissed || len(fake.log) != 2 {
		t.Fatalf("late message: %v", fake.log)
	}

	// A number that is not admin cannot open or close the group.
	fake.group.IsAdmin = false
	if err := st.Resend(ctx, u.TenantID, closeMsg.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	late.Args.SendAt = reloadSendAt(t, st, u.TenantID, course.ID, closeMsg.ID)
	if err := w.Work(ctx, late); err != nil {
		t.Fatal(err)
	}
	c, _ = st.Course(ctx, u.TenantID, course.ID)
	for _, m := range c.Messages {
		if m.ID == closeMsg.ID && (m.Status != schedule.StatusFailed || m.Error == "") {
			t.Fatalf("close without admin: %+v", m)
		}
	}
}

func status(t *testing.T, st *schedule.Store, tenantID, courseID, id int64) string {
	t.Helper()
	c, err := st.Course(context.Background(), tenantID, courseID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range c.Messages {
		if m.ID == id {
			return m.Status
		}
	}
	t.Fatalf("message %d not found", id)
	return ""
}

func reloadSendAt(t *testing.T, st *schedule.Store, tenantID, courseID, id int64) time.Time {
	t.Helper()
	c, err := st.Course(context.Background(), tenantID, courseID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range c.Messages {
		if m.ID == id {
			return m.SendAt
		}
	}
	t.Fatalf("message %d not found", id)
	return time.Time{}
}

func expectIn(t *testing.T, s, want string) {
	t.Helper()
	if !strings.Contains(s, want) {
		t.Fatalf("%q lacks %q", s, want)
	}
}
