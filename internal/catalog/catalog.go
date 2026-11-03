// Package catalog owns what a center sells and how students pay: courses,
// payment accounts and the dollar exchange rate.
package catalog

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

var (
	ErrNotFound = errors.New("not found")
	// ErrInUse means a course has registrations, so it can only be closed.
	ErrInUse = errors.New("course has registrations")
)

// Course status values.
const (
	StatusDraft  = "draft"
	StatusOpen   = "open"
	StatusClosed = "closed"
)

// Currencies a course can be priced in. Students always pay in SDG.
const (
	CurrencySDG = "SDG"
	CurrencyUSD = "USD"
)

// Course is something a center registers students for. Price is a decimal
// string such as "25000" or "49.50", so money never passes through a float.
// StartsOn is a date, "2026-12-01", or empty.
type Course struct {
	ID                int64  `json:"id"`
	Title             string `json:"title"`
	Description       string `json:"description"`
	Price             string `json:"price"`
	Currency          string `json:"currency"`
	StartsOn          string `json:"starts_on"`
	Status            string `json:"status"`
	StudentsGroupLink string `json:"students_group_link"`
	Registrations     int    `json:"registrations"`
}

// CourseInput is what the dashboard sends to create or edit a course.
type CourseInput struct {
	Title             string `json:"title"`
	Description       string `json:"description"`
	Price             string `json:"price"`
	Currency          string `json:"currency"`
	StartsOn          string `json:"starts_on"`
	Status            string `json:"status"`
	StudentsGroupLink string `json:"students_group_link"`
}

// PaymentAccount is a bank or wallet account students transfer to.
type PaymentAccount struct {
	ID            int64  `json:"id"`
	Label         string `json:"label"`
	AccountName   string `json:"account_name"`
	AccountNumber string `json:"account_number"`
}

// PaymentAccountInput is what the dashboard sends for an account.
type PaymentAccountInput struct {
	Label         string `json:"label"`
	AccountName   string `json:"account_name"`
	AccountNumber string `json:"account_number"`
}

// Rate is the center's dollar price in SDG. Rate is empty until set.
type Rate struct {
	Rate      string     `json:"usd_rate"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// Sudan has one time zone; course dates are days there.
const zone = "Africa/Khartoum"

var (
	priceRe = regexp.MustCompile(`^\d{1,12}(\.\d{1,2})?$`)
	rateRe  = regexp.MustCompile(`^\d{1,10}(\.\d{1,4})?$`)
)

// Store reads and writes the catalog. Every method is scoped to a tenant.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const courseColumns = `c.id, c.title, c.description, trim_scale(c.price)::text, c.currency,
	coalesce(to_char(c.starts_at AT TIME ZONE '` + zone + `', 'YYYY-MM-DD'), ''),
	c.status, c.students_group_link,
	(SELECT count(*) FROM registrations r
	  WHERE r.course_id = c.id AND r.status IN ('pending_review', 'approved'))`

func scanCourse(row pgx.Row) (Course, error) {
	var c Course
	err := row.Scan(&c.ID, &c.Title, &c.Description, &c.Price, &c.Currency,
		&c.StartsOn, &c.Status, &c.StudentsGroupLink, &c.Registrations)
	return c, err
}

// Courses lists a tenant's courses, open ones first.
func (s *Store) Courses(ctx context.Context, tenantID int64) ([]Course, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+courseColumns+` FROM courses c WHERE c.tenant_id = $1
		ORDER BY CASE c.status WHEN 'open' THEN 0 WHEN 'draft' THEN 1 ELSE 2 END, c.starts_at NULLS LAST, c.id`, tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Course, error) { return scanCourse(r) })
}

// Course returns one course.
func (s *Store) Course(ctx context.Context, tenantID, id int64) (Course, error) {
	c, err := scanCourse(s.pool.QueryRow(ctx,
		`SELECT `+courseColumns+` FROM courses c WHERE c.tenant_id = $1 AND c.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Course{}, ErrNotFound
	}
	return c, err
}

// CreateCourse adds a course.
func (s *Store) CreateCourse(ctx context.Context, tenantID int64, in CourseInput) (Course, error) {
	if err := s.validateCourse(ctx, tenantID, &in); err != nil {
		return Course{}, err
	}
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO courses (tenant_id, title, description, price, currency, starts_at, status, students_group_link)
		 VALUES ($1, $2, $3, $4::numeric, $5, `+startsAt("$6")+`, $7, $8) RETURNING id`,
		tenantID, in.Title, in.Description, in.Price, in.Currency, in.StartsOn, in.Status, in.StudentsGroupLink).Scan(&id)
	if err != nil {
		return Course{}, err
	}
	return s.Course(ctx, tenantID, id)
}

// UpdateCourse replaces a course's fields.
func (s *Store) UpdateCourse(ctx context.Context, tenantID, id int64, in CourseInput) (Course, error) {
	if err := s.validateCourse(ctx, tenantID, &in); err != nil {
		return Course{}, err
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE courses SET title = $3, description = $4, price = $5::numeric, currency = $6,
		        starts_at = `+startsAt("$7")+`, status = $8, students_group_link = $9
		  WHERE tenant_id = $1 AND id = $2`,
		tenantID, id, in.Title, in.Description, in.Price, in.Currency, in.StartsOn, in.Status, in.StudentsGroupLink)
	if err != nil {
		return Course{}, err
	}
	if tag.RowsAffected() == 0 {
		return Course{}, ErrNotFound
	}
	return s.Course(ctx, tenantID, id)
}

// DeleteCourse removes a course nobody has registered for. A course with
// registrations returns ErrInUse; close it instead.
func (s *Store) DeleteCourse(ctx context.Context, tenantID, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM courses WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation
		return ErrInUse
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// startsAt turns a "YYYY-MM-DD" parameter into the start of that day in
// Sudan, or NULL for an empty string.
func startsAt(param string) string {
	return `(CASE WHEN ` + param + `::text = '' THEN NULL
	              ELSE (` + param + `::text::date)::timestamp AT TIME ZONE '` + zone + `' END)`
}

func (s *Store) validateCourse(ctx context.Context, tenantID int64, in *CourseInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Price = strings.TrimSpace(in.Price)
	in.StartsOn = strings.TrimSpace(in.StartsOn)
	in.StudentsGroupLink = strings.TrimSpace(in.StudentsGroupLink)
	if in.Currency == "" {
		in.Currency = CurrencySDG
	}
	if in.Status == "" {
		in.Status = StatusDraft
	}

	fields := map[string]string{}
	switch n := utf8.RuneCountInString(in.Title); {
	case n == 0:
		fields["title"] = "required"
	case n > 120:
		fields["title"] = "too_long"
	}
	if utf8.RuneCountInString(in.Description) > 2000 {
		fields["description"] = "too_long"
	}
	if !priceRe.MatchString(in.Price) {
		fields["price"] = "invalid"
	}
	if in.Currency != CurrencySDG && in.Currency != CurrencyUSD {
		fields["currency"] = "invalid"
	}
	if in.Status != StatusDraft && in.Status != StatusOpen && in.Status != StatusClosed {
		fields["status"] = "invalid"
	}
	if in.StartsOn != "" {
		if _, err := time.Parse(time.DateOnly, in.StartsOn); err != nil {
			fields["starts_on"] = "invalid"
		}
	}
	if in.StudentsGroupLink != "" && !isGroupLink(in.StudentsGroupLink) {
		fields["students_group_link"] = "invalid"
	}
	// The bot quotes dollar courses in SDG, so an open one needs a rate.
	if in.Status == StatusOpen && in.Currency == CurrencyUSD && fields["currency"] == "" {
		r, err := s.Rate(ctx, tenantID)
		if err != nil {
			return err
		}
		if r.Rate == "" {
			fields["currency"] = "rate_missing"
		}
	}
	return validation.Check(fields)
}

// isGroupLink accepts WhatsApp group invite links.
func isGroupLink(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host != "chat.whatsapp.com" {
		return false
	}
	return len(strings.Trim(u.Path, "/")) > 0
}

// PaymentAccounts lists a tenant's accounts in the order students see them.
func (s *Store) PaymentAccounts(ctx context.Context, tenantID int64) ([]PaymentAccount, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, label, account_name, account_number FROM payment_accounts
		  WHERE tenant_id = $1 ORDER BY sort_order, id`, tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PaymentAccount])
}

// CreatePaymentAccount adds an account at the end of the list.
func (s *Store) CreatePaymentAccount(ctx context.Context, tenantID int64, in PaymentAccountInput) (PaymentAccount, error) {
	if err := validateAccount(&in); err != nil {
		return PaymentAccount{}, err
	}
	a := PaymentAccount{Label: in.Label, AccountName: in.AccountName, AccountNumber: in.AccountNumber}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO payment_accounts (tenant_id, label, account_name, account_number, sort_order)
		 VALUES ($1, $2, $3, $4,
		         (SELECT coalesce(max(sort_order), 0) + 1 FROM payment_accounts WHERE tenant_id = $1))
		 RETURNING id`, tenantID, in.Label, in.AccountName, in.AccountNumber).Scan(&a.ID)
	return a, err
}

// UpdatePaymentAccount replaces an account's fields.
func (s *Store) UpdatePaymentAccount(ctx context.Context, tenantID, id int64, in PaymentAccountInput) (PaymentAccount, error) {
	if err := validateAccount(&in); err != nil {
		return PaymentAccount{}, err
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE payment_accounts SET label = $3, account_name = $4, account_number = $5
		  WHERE tenant_id = $1 AND id = $2`, tenantID, id, in.Label, in.AccountName, in.AccountNumber)
	if err != nil {
		return PaymentAccount{}, err
	}
	if tag.RowsAffected() == 0 {
		return PaymentAccount{}, ErrNotFound
	}
	return PaymentAccount{ID: id, Label: in.Label, AccountName: in.AccountName, AccountNumber: in.AccountNumber}, nil
}

// DeletePaymentAccount removes an account.
func (s *Store) DeletePaymentAccount(ctx context.Context, tenantID, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM payment_accounts WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReorderPaymentAccounts sets the order to ids, which must name every
// account the tenant has, each once.
func (s *Store) ReorderPaymentAccounts(ctx context.Context, tenantID int64, ids []int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var count int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM payment_accounts WHERE tenant_id = $1`, tenantID).Scan(&count); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx,
			`UPDATE payment_accounts p SET sort_order = o.pos
			   FROM unnest($2::bigint[]) WITH ORDINALITY AS o(id, pos)
			  WHERE p.tenant_id = $1 AND p.id = o.id`, tenantID, ids)
		if err != nil {
			return err
		}
		if int(tag.RowsAffected()) != count || len(ids) != count {
			return validation.Check(map[string]string{"ids": "must list every account once"})
		}
		return nil
	})
}

func validateAccount(in *PaymentAccountInput) error {
	in.Label = strings.TrimSpace(in.Label)
	in.AccountName = strings.TrimSpace(in.AccountName)
	in.AccountNumber = strings.TrimSpace(in.AccountNumber)
	fields := map[string]string{}
	for name, v := range map[string]string{"label": in.Label, "account_name": in.AccountName, "account_number": in.AccountNumber} {
		switch n := utf8.RuneCountInString(v); {
		case n == 0:
			fields[name] = "required"
		case n > 100:
			fields[name] = "too_long"
		}
	}
	return validation.Check(fields)
}

// Rate returns the tenant's dollar rate.
func (s *Store) Rate(ctx context.Context, tenantID int64) (Rate, error) {
	var r Rate
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(trim_scale(usd_rate)::text, ''), usd_rate_updated_at FROM tenant_settings WHERE tenant_id = $1`,
		tenantID).Scan(&r.Rate, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rate{}, ErrNotFound
	}
	return r, err
}

// SetRate stores a new dollar rate. Registrations already started keep the
// SDG amount they were quoted.
func (s *Store) SetRate(ctx context.Context, tenantID int64, rate string) (Rate, error) {
	rate = strings.TrimSpace(rate)
	if !rateRe.MatchString(rate) || strings.Trim(rate, "0.") == "" {
		return Rate{}, validation.Check(map[string]string{"usd_rate": "invalid"})
	}
	r := Rate{}
	err := s.pool.QueryRow(ctx,
		`UPDATE tenant_settings SET usd_rate = $2::numeric, usd_rate_updated_at = now()
		  WHERE tenant_id = $1 RETURNING trim_scale(usd_rate)::text, usd_rate_updated_at`, tenantID, rate).Scan(&r.Rate, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rate{}, ErrNotFound
	}
	return r, err
}
