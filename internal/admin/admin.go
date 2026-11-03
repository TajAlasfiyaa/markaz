// Package admin is the platform owner's side: approving centers, granting
// subscriptions by hand, and watching every linked number. Every change it
// makes is written to the audit log.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/bot"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

var ErrNotFound = errors.New("tenant not found")

// Modules a subscription can cover.
const (
	ModuleAutoReply     = "auto_reply"
	ModuleGroupSchedule = "group_schedule"
	ModuleBulkBroadcast = "bulk_broadcast"
)

// ExpiringWithin is how soon an ending subscription is flagged.
const ExpiringWithin = 7 * 24 * time.Hour

// TenantSummary is one row of the centers list.
type TenantSummary struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	OwnerPhone string    `json:"owner_phone"`
	OwnerEmail string    `json:"owner_email"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	Devices    int       `json:"devices"`
	Connected  int       `json:"connected"`
	BotMode    string    `json:"bot_mode"`
	// AutoReplyUntil is when the bot subscription ends, nil if never granted.
	AutoReplyUntil *time.Time `json:"auto_reply_until"`
}

// Entitlement is one granted period of a module.
type Entitlement struct {
	ID        int64     `json:"id"`
	Module    string    `json:"module"`
	StartsAt  time.Time `json:"starts_at"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// Device is a linked number as the admin sees it.
type Device struct {
	ID         int64      `json:"id"`
	TenantID   int64      `json:"tenant_id"`
	TenantName string     `json:"tenant_name"`
	Role       string     `json:"role"`
	JID        string     `json:"jid"`
	Status     string     `json:"status"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	PairedAt   *time.Time `json:"paired_at"`
}

// AuditEntry is one logged change.
type AuditEntry struct {
	Action    string          `json:"action"`
	Actor     string          `json:"actor"`
	Details   json.RawMessage `json:"details"`
	CreatedAt time.Time       `json:"created_at"`
}

// TenantDetail is everything on a center's admin page.
type TenantDetail struct {
	TenantSummary
	Entitlements []Entitlement `json:"entitlements"`
	DeviceList   []Device      `json:"device_list"`
	Audit        []AuditEntry  `json:"audit"`
}

type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, now: time.Now} }

const summaryColumns = `t.id, t.name, t.owner_phone, coalesce(o.email, ''), t.status, t.created_at,
	(SELECT count(*) FROM devices d WHERE d.tenant_id = t.id) AS devices,
	(SELECT count(*) FROM devices d WHERE d.tenant_id = t.id AND d.status = 'connected') AS connected,
	coalesce(ts.bot_mode, 'off') AS bot_mode,
	(SELECT max(e.expires_at) FROM entitlements e WHERE e.tenant_id = t.id AND e.module = 'auto_reply') AS auto_reply_until`

const summaryFrom = ` FROM tenants t
	LEFT JOIN tenant_settings ts ON ts.tenant_id = t.id
	LEFT JOIN LATERAL (SELECT email FROM users WHERE tenant_id = t.id AND role = 'owner' ORDER BY id LIMIT 1) o ON true`

func scanSummary(row pgx.Row) (TenantSummary, error) {
	var t TenantSummary
	err := row.Scan(&t.ID, &t.Name, &t.OwnerPhone, &t.OwnerEmail, &t.Status, &t.CreatedAt,
		&t.Devices, &t.Connected, &t.BotMode, &t.AutoReplyUntil)
	return t, err
}

// Tenants lists centers. filter is "pending", "expiring" (bot subscription
// ends within ExpiringWithin or already ended), or "" for all.
func (s *Store) Tenants(ctx context.Context, filter string) ([]TenantSummary, error) {
	now := s.now()
	rows, err := s.pool.Query(ctx, `SELECT * FROM (SELECT `+summaryColumns+summaryFrom+`) x
		WHERE CASE $1
		        WHEN 'pending' THEN x.status = 'pending'
		        WHEN 'expiring' THEN x.status = 'active' AND (x.auto_reply_until IS NULL OR x.auto_reply_until < $2)
		        ELSE true END
		ORDER BY CASE WHEN x.status = 'pending' THEN 0 ELSE 1 END, x.created_at DESC`,
		filter, now.Add(ExpiringWithin))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TenantSummary, error) { return scanSummary(r) })
}

// Tenant returns one center with its subscriptions, numbers and history.
func (s *Store) Tenant(ctx context.Context, id int64) (TenantDetail, error) {
	sum, err := scanSummary(s.pool.QueryRow(ctx, `SELECT `+summaryColumns+summaryFrom+` WHERE t.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return TenantDetail{}, ErrNotFound
	}
	if err != nil {
		return TenantDetail{}, err
	}
	d := TenantDetail{TenantSummary: sum}

	rows, err := s.pool.Query(ctx,
		`SELECT id, module, starts_at, expires_at, created_at FROM entitlements
		  WHERE tenant_id = $1 ORDER BY expires_at DESC`, id)
	if err != nil {
		return TenantDetail{}, err
	}
	if d.Entitlements, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Entitlement]); err != nil {
		return TenantDetail{}, err
	}
	if d.DeviceList, err = s.devices(ctx, id); err != nil {
		return TenantDetail{}, err
	}
	rows, err = s.pool.Query(ctx,
		`SELECT a.action, coalesce(u.email, ''), a.details, a.created_at
		   FROM audit_log a LEFT JOIN users u ON u.id = a.user_id
		  WHERE a.tenant_id = $1 ORDER BY a.created_at DESC LIMIT 50`, id)
	if err != nil {
		return TenantDetail{}, err
	}
	if d.Audit, err = pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry]); err != nil {
		return TenantDetail{}, err
	}
	return d, nil
}

// Devices lists every number on the platform, problems first.
func (s *Store) Devices(ctx context.Context) ([]Device, error) {
	return s.devices(ctx, 0)
}

func (s *Store) devices(ctx context.Context, tenantID int64) ([]Device, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT d.id, d.tenant_id, t.name, d.role, coalesce(d.jid, ''), d.status, d.last_seen_at, d.paired_at
		   FROM devices d JOIN tenants t ON t.id = d.tenant_id
		  WHERE $1 = 0 OR d.tenant_id = $1
		  ORDER BY CASE d.status WHEN 'logged_out' THEN 0 WHEN 'disconnected' THEN 1 WHEN 'new' THEN 3 ELSE 2 END,
		           t.name, d.id`, tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Device])
}

// SetStatus activates or suspends a center.
func (s *Store) SetStatus(ctx context.Context, adminID, tenantID int64, status string) error {
	if status != account.TenantActive && status != account.TenantSuspended {
		return validation.Check(map[string]string{"status": "invalid"})
	}
	return s.change(ctx, adminID, tenantID, "tenant."+status, map[string]any{"status": status}, func(tx pgx.Tx) (int64, error) {
		tag, err := tx.Exec(ctx, `UPDATE tenants SET status = $2 WHERE id = $1`, tenantID, status)
		return tag.RowsAffected(), err
	})
}

// Grant extends a module by days: from the end of its current period if
// one is running, otherwise from now.
func (s *Store) Grant(ctx context.Context, adminID, tenantID int64, module string, days int) (Entitlement, error) {
	fields := map[string]string{}
	if module != ModuleAutoReply && module != ModuleGroupSchedule && module != ModuleBulkBroadcast {
		fields["module"] = "invalid"
	}
	if days < 1 || days > 366 {
		fields["days"] = "invalid"
	}
	if err := validation.Check(fields); err != nil {
		return Entitlement{}, err
	}
	var e Entitlement
	err := s.change(ctx, adminID, tenantID, "entitlement.grant", map[string]any{"module": module, "days": days}, func(tx pgx.Tx) (int64, error) {
		var err error
		e, err = s.grantTx(ctx, tx, tenantID, module, days)
		if errors.Is(err, ErrNotFound) {
			return 0, nil
		}
		return 1, err
	})
	return e, err
}

// grantTx extends module by days inside tx, returning ErrNotFound when the
// tenant does not exist.
func (s *Store) grantTx(ctx context.Context, tx pgx.Tx, tenantID int64, module string, days int) (Entitlement, error) {
	// Lock the tenant so two grants at once both extend, not overlap.
	var locked bool
	err := tx.QueryRow(ctx, `SELECT true FROM tenants WHERE id = $1 FOR UPDATE`, tenantID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entitlement{}, ErrNotFound
	}
	if err != nil {
		return Entitlement{}, err
	}
	var e Entitlement
	err = tx.QueryRow(ctx,
		`WITH current AS (
		     SELECT greatest($3::timestamptz, coalesce(max(expires_at), $3)) AS start
		       FROM entitlements WHERE tenant_id = $1 AND module = $2)
		 INSERT INTO entitlements (tenant_id, module, starts_at, expires_at)
		 SELECT $1, $2, start, start + make_interval(days => $4) FROM current
		 RETURNING id, module, starts_at, expires_at, created_at`,
		tenantID, module, s.now(), days).Scan(&e.ID, &e.Module, &e.StartsAt, &e.ExpiresAt, &e.CreatedAt)
	return e, err
}

// SetOwnerPhone corrects the number alerts fall back to.
func (s *Store) SetOwnerPhone(ctx context.Context, adminID, tenantID int64, phone string) (string, error) {
	n, ok := bot.NormalizePhone(phone)
	if !ok {
		return "", validation.Check(map[string]string{"owner_phone": "invalid"})
	}
	err := s.change(ctx, adminID, tenantID, "tenant.owner_phone", map[string]any{"owner_phone": n}, func(tx pgx.Tx) (int64, error) {
		tag, err := tx.Exec(ctx, `UPDATE tenants SET owner_phone = $2 WHERE id = $1`, tenantID, n)
		return tag.RowsAffected(), err
	})
	return n, err
}

// change runs apply and logs it in one transaction. apply reports how many
// rows it touched; zero means the tenant does not exist.
func (s *Store) change(ctx context.Context, adminID, tenantID int64, action string, details map[string]any, apply func(pgx.Tx) (int64, error)) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := apply(tx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return auditRaw(ctx, tx, adminID, tenantID, action, raw)
	})
}

func audit(ctx context.Context, tx pgx.Tx, adminID, tenantID int64, action string, details map[string]any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return auditRaw(ctx, tx, adminID, tenantID, action, raw)
}

func auditRaw(ctx context.Context, tx pgx.Tx, adminID, tenantID int64, action string, raw []byte) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO audit_log (tenant_id, user_id, action, target_type, target_id, details)
		 VALUES ($1, $2, $3, 'tenant', $1, $4)`, tenantID, adminID, action, raw)
	return err
}
