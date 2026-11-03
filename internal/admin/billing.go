package admin

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

var (
	ErrPlanNotFound    = errors.New("plan not found")
	ErrPaymentNotFound = errors.New("payment not found")
	ErrNotPending      = errors.New("payment already reviewed")
)

// Plan is a price for one module. Prices change often in Sudan, so they are
// data the admin edits, never constants.
type Plan struct {
	ID         int64  `json:"id"`
	Module     string `json:"module"`
	Name       string `json:"name"`
	PriceSDG   string `json:"price_sdg"`
	PeriodDays int    `json:"period_days"`
	Active     bool   `json:"active"`
}

// PlanInput is what the admin edits.
type PlanInput struct {
	Module     string `json:"module"`
	Name       string `json:"name"`
	PriceSDG   string `json:"price_sdg"`
	PeriodDays int    `json:"period_days"`
	Active     bool   `json:"active"`
}

// Account is one of the platform's own payment accounts.
type Account struct {
	ID            int64  `json:"id"`
	Label         string `json:"label"`
	AccountName   string `json:"account_name"`
	AccountNumber string `json:"account_number"`
}

// Payment is a center's subscription payment waiting for, or past, review.
type Payment struct {
	ID            int64      `json:"id"`
	TenantID      int64      `json:"tenant_id"`
	TenantName    string     `json:"tenant_name"`
	PlanName      string     `json:"plan_name"`
	Module        string     `json:"module"`
	Months        int        `json:"months"`
	AmountSDG     string     `json:"amount_sdg"`
	ReceiptFileID int64      `json:"receipt_file_id"`
	Status        string     `json:"status"`
	RejectReason  string     `json:"reject_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
}

var priceRe = regexp.MustCompile(`^\d{1,12}(\.\d{1,2})?$`)

// Plans lists every plan, active ones first.
func (s *Store) Plans(ctx context.Context) ([]Plan, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, module, name, trim_scale(price_sdg)::text, period_days, active FROM plans
		  ORDER BY active DESC, module, price_sdg`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Plan])
}

// SavePlan creates a plan when id is 0, or updates it.
func (s *Store) SavePlan(ctx context.Context, id int64, in PlanInput) (Plan, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.PriceSDG = strings.TrimSpace(in.PriceSDG)
	fields := map[string]string{}
	if in.Module != ModuleAutoReply && in.Module != ModuleGroupSchedule && in.Module != ModuleBulkBroadcast {
		fields["module"] = "invalid"
	}
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > 80 {
		fields["name"] = "required"
	}
	if !priceRe.MatchString(in.PriceSDG) {
		fields["price_sdg"] = "invalid"
	}
	if in.PeriodDays < 1 || in.PeriodDays > 366 {
		fields["period_days"] = "invalid"
	}
	if err := validation.Check(fields); err != nil {
		return Plan{}, err
	}
	p := Plan{ID: id, Module: in.Module, Name: in.Name, PeriodDays: in.PeriodDays, Active: in.Active}
	var err error
	if id == 0 {
		err = s.pool.QueryRow(ctx,
			`INSERT INTO plans (module, name, price_sdg, period_days, active) VALUES ($1, $2, $3::numeric, $4, $5)
			 RETURNING id, trim_scale(price_sdg)::text`, in.Module, in.Name, in.PriceSDG, in.PeriodDays, in.Active).Scan(&p.ID, &p.PriceSDG)
	} else {
		err = s.pool.QueryRow(ctx,
			`UPDATE plans SET module = $2, name = $3, price_sdg = $4::numeric, period_days = $5, active = $6, updated_at = now()
			  WHERE id = $1 RETURNING trim_scale(price_sdg)::text`, id, in.Module, in.Name, in.PriceSDG, in.PeriodDays, in.Active).Scan(&p.PriceSDG)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, ErrPlanNotFound
	}
	return p, err
}

// Accounts lists the platform's payment accounts in display order.
func (s *Store) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, label, account_name, account_number FROM platform_payment_accounts ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Account])
}

// SetAccounts replaces the platform's payment accounts, in order.
func (s *Store) SetAccounts(ctx context.Context, accounts []Account) ([]Account, error) {
	if len(accounts) > 10 {
		return nil, validation.Check(map[string]string{"accounts": "too_many"})
	}
	for i := range accounts {
		a := &accounts[i]
		a.Label, a.AccountName, a.AccountNumber = strings.TrimSpace(a.Label), strings.TrimSpace(a.AccountName), strings.TrimSpace(a.AccountNumber)
		if a.Label == "" || a.AccountName == "" || a.AccountNumber == "" {
			return nil, validation.Check(map[string]string{"accounts": "incomplete"})
		}
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM platform_payment_accounts`); err != nil {
			return err
		}
		for i := range accounts {
			a := &accounts[i]
			if err := tx.QueryRow(ctx,
				`INSERT INTO platform_payment_accounts (label, account_name, account_number, sort_order)
				 VALUES ($1, $2, $3, $4) RETURNING id`, a.Label, a.AccountName, a.AccountNumber, i).Scan(&a.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return accounts, err
}

const paymentColumns = `p.id, p.tenant_id, t.name, pl.name, pl.module, p.months, trim_scale(p.amount_sdg)::text,
	coalesce(p.receipt_file_id, 0), p.status, p.reject_reason, p.created_at, p.reviewed_at`

const paymentFrom = ` FROM subscription_payments p
	JOIN tenants t ON t.id = p.tenant_id
	JOIN plans pl ON pl.id = p.plan_id`

// Payments lists subscription payments with status, or all when empty,
// oldest pending first so nobody waits longest.
func (s *Store) Payments(ctx context.Context, status string) ([]Payment, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+paymentColumns+paymentFrom+`
		WHERE $1 = '' OR p.status = $1
		ORDER BY CASE WHEN p.status = 'pending' THEN 0 ELSE 1 END,
		         CASE WHEN p.status = 'pending' THEN p.created_at END,
		         p.created_at DESC
		LIMIT 200`, status)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Payment])
}

// ApprovePayment accepts a payment and extends the module by the months
// paid for, in one transaction with the audit entry.
func (s *Store) ApprovePayment(ctx context.Context, adminID, paymentID int64) error {
	var tenantID int64
	var module string
	var days int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`UPDATE subscription_payments p SET status = 'approved', reviewed_by = $2, reviewed_at = now()
			   FROM plans pl
			  WHERE p.id = $1 AND p.status = 'pending' AND pl.id = p.plan_id
			  RETURNING p.tenant_id, pl.module, p.months * pl.period_days`, paymentID, adminID).Scan(&tenantID, &module, &days)
		if errors.Is(err, pgx.ErrNoRows) {
			return s.paymentMissing(ctx, tx, paymentID)
		}
		if err != nil {
			return err
		}
		e, err := s.grantTx(ctx, tx, tenantID, module, days)
		if err != nil {
			return err
		}
		return audit(ctx, tx, adminID, tenantID, "payment.approve",
			map[string]any{"payment_id": paymentID, "module": module, "days": days, "until": e.ExpiresAt})
	})
	return err
}

// RejectPayment turns a payment down with a reason the center sees.
func (s *Store) RejectPayment(ctx context.Context, adminID, paymentID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > 300 {
		return validation.Check(map[string]string{"reason": "required"})
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var tenantID int64
		err := tx.QueryRow(ctx,
			`UPDATE subscription_payments SET status = 'rejected', reject_reason = $3, reviewed_by = $2, reviewed_at = now()
			  WHERE id = $1 AND status = 'pending' RETURNING tenant_id`, paymentID, adminID, reason).Scan(&tenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return s.paymentMissing(ctx, tx, paymentID)
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, adminID, tenantID, "payment.reject", map[string]any{"payment_id": paymentID, "reason": reason})
	})
}

// paymentMissing explains why a pending payment was not found.
func (s *Store) paymentMissing(ctx context.Context, tx pgx.Tx, id int64) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subscription_payments WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrNotPending
	}
	return ErrPaymentNotFound
}
