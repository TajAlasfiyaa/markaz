package catalog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
)

func newTenant(t *testing.T, pool *pgxpool.Pool, email string) int64 {
	t.Helper()
	u, err := account.NewStore(pool).Signup(context.Background(), account.SignupInput{
		CenterName: "مركز", OwnerPhone: "0912345678", Email: email, Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	return u.TenantID
}

func fieldErr(t *testing.T, err error, field, want string) {
	t.Helper()
	var verr *validation.Error
	if !errors.As(err, &verr) {
		t.Fatalf("want validation error on %s, got %v", field, err)
	}
	if got := verr.Fields[field]; got != want {
		t.Fatalf("field %s = %q, want %q (all: %v)", field, got, want, verr.Fields)
	}
}

func TestCourses(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	store := catalog.NewStore(pool)
	tenant := newTenant(t, pool, "a@example.com")
	other := newTenant(t, pool, "b@example.com")

	_, err := store.CreateCourse(ctx, tenant, catalog.CourseInput{Title: " ", Price: "12.345"})
	fieldErr(t, err, "title", "required")
	fieldErr(t, err, "price", "invalid")
	_, err = store.CreateCourse(ctx, tenant, catalog.CourseInput{Title: "x", Price: "1", StudentsGroupLink: "https://evil.example/abc"})
	fieldErr(t, err, "students_group_link", "invalid")

	c, err := store.CreateCourse(ctx, tenant, catalog.CourseInput{
		Title: " دورة الإنجليزي ", Price: "25000.50", StartsOn: "2026-12-01",
		StudentsGroupLink: "https://chat.whatsapp.com/AbCdEf123",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Title != "دورة الإنجليزي" || c.Price != "25000.5" || c.Currency != "SDG" ||
		c.Status != "draft" || c.StartsOn != "2026-12-01" || c.Registrations != 0 {
		t.Fatalf("created course: %+v", c)
	}

	if _, err := store.Course(ctx, other, c.ID); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("other tenant read the course: %v", err)
	}
	if _, err := store.UpdateCourse(ctx, other, c.ID, catalog.CourseInput{Title: "x", Price: "1"}); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("other tenant edited the course: %v", err)
	}

	// An open dollar course needs a rate first.
	usd := catalog.CourseInput{Title: "Python", Price: "50", Currency: "USD", Status: "open"}
	_, err = store.UpdateCourse(ctx, tenant, c.ID, usd)
	fieldErr(t, err, "currency", "rate_missing")
	if _, err := store.SetRate(ctx, tenant, "0"); err == nil {
		t.Fatal("zero rate accepted")
	}
	r, err := store.SetRate(ctx, tenant, "2600.00")
	if err != nil || r.Rate != "2600" || r.UpdatedAt == nil {
		t.Fatalf("set rate: %+v %v", r, err)
	}
	c, err = store.UpdateCourse(ctx, tenant, c.ID, usd)
	if err != nil || c.Status != "open" || c.StartsOn != "" {
		t.Fatalf("update: %+v %v", c, err)
	}

	list, err := store.Courses(ctx, tenant)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	if list, _ := store.Courses(ctx, other); len(list) != 0 {
		t.Fatalf("other tenant sees %d courses", len(list))
	}

	// A course with a registration cannot be deleted.
	var contact int64
	if err := pool.QueryRow(ctx, `INSERT INTO contacts (tenant_id, jid) VALUES ($1, 'x@s.whatsapp.net') RETURNING id`, tenant).Scan(&contact); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO registrations (tenant_id, number, course_id, contact_id, status)
		VALUES ($1, 1, $2, $3, 'pending_review')`, tenant, c.ID, contact); err != nil {
		t.Fatal(err)
	}
	if c, _ := store.Course(ctx, tenant, c.ID); c.Registrations != 1 {
		t.Fatalf("registrations = %d", c.Registrations)
	}
	if err := store.DeleteCourse(ctx, tenant, c.ID); !errors.Is(err, catalog.ErrInUse) {
		t.Fatalf("delete used course: %v", err)
	}

	empty, err := store.CreateCourse(ctx, tenant, catalog.CourseInput{Title: "y", Price: "0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteCourse(ctx, other, empty.ID); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("other tenant deleted: %v", err)
	}
	if err := store.DeleteCourse(ctx, tenant, empty.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPaymentAccounts(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	store := catalog.NewStore(pool)
	tenant := newTenant(t, pool, "a@example.com")
	other := newTenant(t, pool, "b@example.com")

	_, err := store.CreatePaymentAccount(ctx, tenant, catalog.PaymentAccountInput{Label: "بنكك"})
	fieldErr(t, err, "account_number", "required")

	var ids []int64
	for _, label := range []string{"بنكك", "فوري", "أوكاش"} {
		a, err := store.CreatePaymentAccount(ctx, tenant, catalog.PaymentAccountInput{
			Label: label, AccountName: "مركز التجربة", AccountNumber: "1234567",
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}

	if err := store.ReorderPaymentAccounts(ctx, tenant, []int64{ids[2], ids[0]}); err == nil {
		t.Fatal("partial reorder accepted")
	}
	if err := store.ReorderPaymentAccounts(ctx, tenant, []int64{ids[2], ids[0], ids[0]}); err == nil {
		t.Fatal("reorder with a duplicate accepted")
	}
	if err := store.ReorderPaymentAccounts(ctx, tenant, []int64{ids[2], ids[0], ids[1]}); err != nil {
		t.Fatal(err)
	}
	list, err := store.PaymentAccounts(ctx, tenant)
	if err != nil || len(list) != 3 || list[0].Label != "أوكاش" || list[2].Label != "فوري" {
		t.Fatalf("order: %+v %v", list, err)
	}

	if _, err := store.UpdatePaymentAccount(ctx, other, ids[0], catalog.PaymentAccountInput{Label: "x", AccountName: "x", AccountNumber: "x"}); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("other tenant edited: %v", err)
	}
	if err := store.DeletePaymentAccount(ctx, other, ids[0]); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("other tenant deleted: %v", err)
	}
	if err := store.DeletePaymentAccount(ctx, tenant, ids[0]); err != nil {
		t.Fatal(err)
	}
	if list, _ := store.PaymentAccounts(ctx, tenant); len(list) != 2 {
		t.Fatalf("after delete: %d accounts", len(list))
	}
}
