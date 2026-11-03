package registrations_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/bot"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
	"github.com/TajAlasfiyaa/markaz/internal/registrations"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

type fakeJobs struct{ queued []river.JobArgs }

func (f *fakeJobs) InsertTx(_ context.Context, _ pgx.Tx, args river.JobArgs, _ *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	f.queued = append(f.queued, args)
	return &rivertype.JobInsertResult{}, nil
}

type fixture struct {
	pool   *pgxpool.Pool
	store  *registrations.Store
	jobs   *fakeJobs
	files  *files.Store
	tenant int64
	user   int64
	course int64
	device int64
}

func setup(t *testing.T, email string, pool *pgxpool.Pool) fixture {
	t.Helper()
	ctx := context.Background()
	if pool == nil {
		pool = testdb.New(t)
	}
	u, err := account.NewStore(pool).Signup(ctx, account.SignupInput{
		CenterName: "مركز", OwnerPhone: "0912345678", Email: email, Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalog.NewStore(pool).CreateCourse(ctx, u.TenantID, catalog.CourseInput{
		Title: "دورة الإنجليزي", Price: "25000", Status: "open", StudentsGroupLink: "https://chat.whatsapp.com/Group123",
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := wa.NewDeviceStore(pool).Create(ctx, u.TenantID, wa.RoleRegistration)
	if err != nil {
		t.Fatal(err)
	}
	jobs := &fakeJobs{}
	store := registrations.NewStore(pool, bot.NewStore(pool))
	store.SetJobs(jobs)
	return fixture{pool: pool, store: store, jobs: jobs, files: files.NewStore(pool, t.TempDir()),
		tenant: u.TenantID, user: u.ID, course: c.ID, device: d.ID}
}

// submit adds a registration the way the bot leaves it: pending review,
// with an ID photo and a receipt.
func (f fixture) submit(t *testing.T, number int, name, phone string, receipt []byte) int64 {
	t.Helper()
	ctx := context.Background()
	jid := phone + "@s.whatsapp.net"
	var contact, id int64
	err := f.pool.QueryRow(ctx, `INSERT INTO contacts (tenant_id, jid, phone, display_name) VALUES ($1, $2, $3, 'WA name')
		RETURNING id`, f.tenant, jid, phone).Scan(&contact)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO conversations (tenant_id, device_id, contact_id, state) VALUES ($1, $2, $3, 'done')`,
		f.tenant, f.device, contact); err != nil {
		t.Fatal(err)
	}
	err = f.pool.QueryRow(ctx, `INSERT INTO registrations (tenant_id, number, course_id, contact_id, status, price_shown, amount_sdg, data)
		VALUES ($1, $2, $3, $4, 'pending_review', '25000 SDG', 25000, jsonb_build_object('full_name', $5::text))
		RETURNING id`, f.tenant, number, f.course, contact, name).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	idDoc, err := f.files.Save(ctx, f.tenant, id, files.KindIDDocument, "image/jpeg", []byte("id of "+name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE registrations SET data = data || jsonb_build_object('id_document', jsonb_build_object('file_id', $2::bigint)) WHERE id = $1`,
		id, idDoc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.files.Save(ctx, f.tenant, id, files.KindReceipt, "image/jpeg", receipt); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReview(t *testing.T) {
	f := setup(t, "a@example.com", nil)
	ctx := context.Background()
	first := f.submit(t, 1, "محمد أحمد", "249911111111", []byte("receipt A"))
	second := f.submit(t, 2, "سارة علي", "249922222222", []byte("receipt A")) // the same receipt again
	f.submit(t, 3, "عمر حسن", "249933333333", []byte("receipt B"))

	list, err := f.store.List(ctx, f.tenant, registrations.Filter{})
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %d %v", len(list), err)
	}
	dups := 0
	for _, s := range list {
		if s.DuplicateReceipt {
			dups++
		}
	}
	if dups != 2 {
		t.Fatalf("duplicate receipts flagged = %d, want 2", dups)
	}
	for q, want := range map[string]int{"سارة": 1, "249933": 1, "3": 1, "WA name": 3, "nobody": 0} {
		got, err := f.store.List(ctx, f.tenant, registrations.Filter{Query: q})
		if err != nil || len(got) != want {
			t.Errorf("search %q: %d results, want %d (%v)", q, len(got), want, err)
		}
	}

	d, err := f.store.Get(ctx, f.tenant, first)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "محمد أحمد" || len(d.Answers) != 2 || d.Answers[0].Label == "full_name" ||
		d.Answers[1].File == nil || len(d.Receipts) != 1 || !d.Receipts[0].Duplicate {
		t.Fatalf("detail: %+v", d)
	}

	if err := f.store.Approve(ctx, f.tenant, first, f.user); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Approve(ctx, f.tenant, first, f.user); !errors.Is(err, registrations.ErrNotPending) {
		t.Fatalf("approve twice: %v", err)
	}
	var verr *validation.Error
	if err := f.store.Reject(ctx, f.tenant, second, f.user, " "); !errors.As(err, &verr) {
		t.Fatalf("reject without reason: %v", err)
	}
	if err := f.store.Reject(ctx, f.tenant, second, f.user, "الإشعار مستخدم قبل كده"); err != nil {
		t.Fatal(err)
	}
	if len(f.jobs.queued) != 2 {
		t.Fatalf("queued %d jobs, want 2", len(f.jobs.queued))
	}

	counts, err := f.store.Counts(ctx, f.tenant)
	if err != nil || counts["pending_review"] != 1 || counts["approved"] != 1 || counts["rejected"] != 1 {
		t.Fatalf("counts: %v %v", counts, err)
	}
	if got, _ := f.store.List(ctx, f.tenant, registrations.Filter{Status: "approved"}); len(got) != 1 || got[0].ID != first {
		t.Fatalf("approved tab: %+v", got)
	}
	if d, _ := f.store.Get(ctx, f.tenant, first); d.ReviewedBy != "a@example.com" || d.ReviewedAt == nil {
		t.Fatalf("reviewer not recorded: %+v", d)
	}

	msg, err := f.store.DecisionMessage(ctx, f.tenant, first)
	if err != nil || msg.DeviceID != f.device || msg.Chat != "249911111111@s.whatsapp.net" ||
		!strings.Contains(msg.Text, "مبروك") || !strings.Contains(msg.Text, "https://chat.whatsapp.com/Group123") {
		t.Fatalf("approval message: %+v %v", msg, err)
	}
	msg, err = f.store.DecisionMessage(ctx, f.tenant, second)
	if err != nil || !strings.Contains(msg.Text, "الإشعار مستخدم قبل كده") || !strings.Contains(msg.Text, "#2") {
		t.Fatalf("rejection message: %+v %v", msg, err)
	}

	// Another center sees none of it.
	other := setup(t, "b@example.com", f.pool)
	if _, err := other.store.Get(ctx, other.tenant, first); !errors.Is(err, registrations.ErrNotFound) {
		t.Fatalf("other tenant read: %v", err)
	}
	if err := other.store.Approve(ctx, other.tenant, f.submitLater(t), other.user); !errors.Is(err, registrations.ErrNotFound) {
		t.Fatalf("other tenant approved: %v", err)
	}
	if list, _ := other.store.List(ctx, other.tenant, registrations.Filter{}); len(list) != 0 {
		t.Fatalf("other tenant lists %d", len(list))
	}
	if _, _, err := other.files.Path(ctx, other.tenant, d.Receipts[0].ID); !errors.Is(err, files.ErrNotFound) {
		t.Fatalf("other tenant opened a file: %v", err)
	}
}

// submitLater adds one more pending registration to f's tenant.
func (f fixture) submitLater(t *testing.T) int64 {
	return f.submit(t, 4, "خالد", "249944444444", []byte("receipt C"))
}
