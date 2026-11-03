// Package billing is the center's side of its subscription: what it has,
// what it can buy, and sending the platform a payment receipt to review.
package billing

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

// ErrPending means the center already has a payment waiting for review.
var ErrPending = errors.New("a payment is already waiting for review")

// MaxReceiptBytes caps an uploaded receipt.
const MaxReceiptBytes = 5 << 20

// Module is one feature and how long the center has it.
type Module struct {
	Module string     `json:"module"`
	Until  *time.Time `json:"until"`
}

// Plan is a package the center can pay for.
type Plan struct {
	ID         int64  `json:"id"`
	Module     string `json:"module"`
	Name       string `json:"name"`
	PriceSDG   string `json:"price_sdg"`
	PeriodDays int    `json:"period_days"`
}

// Account is where the center sends the money.
type Account struct {
	Label         string `json:"label"`
	AccountName   string `json:"account_name"`
	AccountNumber string `json:"account_number"`
}

// Payment is one the center sent.
type Payment struct {
	ID           int64     `json:"id"`
	PlanName     string    `json:"plan_name"`
	Months       int       `json:"months"`
	AmountSDG    string    `json:"amount_sdg"`
	Status       string    `json:"status"`
	RejectReason string    `json:"reject_reason"`
	CreatedAt    time.Time `json:"created_at"`
}

// Overview is the subscription page.
type Overview struct {
	Modules  []Module  `json:"modules"`
	Plans    []Plan    `json:"plans"`
	Accounts []Account `json:"accounts"`
	Payments []Payment `json:"payments"`
}

type Store struct {
	pool  *pgxpool.Pool
	files *files.Store
}

func NewStore(pool *pgxpool.Pool, fs *files.Store) *Store { return &Store{pool: pool, files: fs} }

// Overview returns a tenant's subscription page.
func (s *Store) Overview(ctx context.Context, tenantID int64) (Overview, error) {
	var o Overview
	rows, err := s.pool.Query(ctx,
		`SELECT m.module, (SELECT max(expires_at) FROM entitlements e WHERE e.tenant_id = $1 AND e.module = m.module)
		   FROM unnest(ARRAY['auto_reply', 'group_schedule', 'bulk_broadcast']) AS m(module)`, tenantID)
	if err != nil {
		return Overview{}, err
	}
	if o.Modules, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Module]); err != nil {
		return Overview{}, err
	}
	rows, err = s.pool.Query(ctx,
		`SELECT id, module, name, trim_scale(price_sdg)::text, period_days FROM plans
		  WHERE active ORDER BY module, price_sdg`)
	if err != nil {
		return Overview{}, err
	}
	if o.Plans, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Plan]); err != nil {
		return Overview{}, err
	}
	rows, err = s.pool.Query(ctx,
		`SELECT label, account_name, account_number FROM platform_payment_accounts ORDER BY sort_order, id`)
	if err != nil {
		return Overview{}, err
	}
	if o.Accounts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Account]); err != nil {
		return Overview{}, err
	}
	rows, err = s.pool.Query(ctx,
		`SELECT p.id, pl.name, p.months, trim_scale(p.amount_sdg)::text, p.status, p.reject_reason, p.created_at
		   FROM subscription_payments p JOIN plans pl ON pl.id = p.plan_id
		  WHERE p.tenant_id = $1 ORDER BY p.created_at DESC LIMIT 50`, tenantID)
	if err != nil {
		return Overview{}, err
	}
	if o.Payments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Payment]); err != nil {
		return Overview{}, err
	}
	return o, nil
}

// Submit records a payment for months of plan with its receipt. The amount
// comes from the plan's price, never from what the center sends.
func (s *Store) Submit(ctx context.Context, tenantID, planID int64, months int, contentType string, receipt []byte) (Payment, error) {
	fields := map[string]string{}
	if months < 1 || months > 12 {
		fields["months"] = "invalid"
	}
	switch {
	case len(receipt) == 0:
		fields["receipt"] = "required"
	case len(receipt) > MaxReceiptBytes:
		fields["receipt"] = "too_large"
	case !files.Allowed(contentType):
		fields["receipt"] = "type"
	}
	var planName, price string
	err := s.pool.QueryRow(ctx, `SELECT name, price_sdg::text FROM plans WHERE id = $1 AND active`, planID).Scan(&planName, &price)
	if errors.Is(err, pgx.ErrNoRows) {
		fields["plan_id"] = "invalid"
	} else if err != nil {
		return Payment{}, err
	}
	if err := validation.Check(fields); err != nil {
		return Payment{}, err
	}

	var pending bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM subscription_payments WHERE tenant_id = $1 AND status = 'pending')`,
		tenantID).Scan(&pending); err != nil {
		return Payment{}, err
	}
	if pending {
		return Payment{}, ErrPending
	}

	saved, err := s.files.Save(ctx, tenantID, 0, files.KindSubscription, contentType, receipt)
	if err != nil {
		return Payment{}, err
	}
	p := Payment{PlanName: planName, Months: months, Status: "pending"}
	err = s.pool.QueryRow(ctx,
		`INSERT INTO subscription_payments (tenant_id, plan_id, months, amount_sdg, receipt_file_id)
		 VALUES ($1, $2, $3::integer, $4::numeric * $3::integer, $5)
		 RETURNING id, trim_scale(amount_sdg)::text, created_at`,
		tenantID, planID, months, price, saved.ID).Scan(&p.ID, &p.AmountSDG, &p.CreatedAt)
	return p, err
}
