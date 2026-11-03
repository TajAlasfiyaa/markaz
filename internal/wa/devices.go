package wa

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Device roles: a registration number answers students; a marketing number
// posts to groups, so a ban on it never stops registrations.
const (
	RoleRegistration = "registration"
	RoleMarketing    = "marketing"
)

// Device status values, as stored in devices.status.
const (
	StatusNew          = "new"
	StatusConnected    = "connected"
	StatusDisconnected = "disconnected"
	StatusLoggedOut    = "logged_out"
)

var ErrDeviceNotFound = errors.New("device not found")

// Device is one WhatsApp number linked by a tenant.
type Device struct {
	ID            int64      `json:"id"`
	TenantID      int64      `json:"-"`
	Role          string     `json:"role"`
	JID           string     `json:"jid"`
	Status        string     `json:"status"`
	PairedAt      *time.Time `json:"paired_at"`
	CooldownUntil *time.Time `json:"cooldown_until"`
	LastSeenAt    *time.Time `json:"last_seen_at"`
}

// DeviceStore reads and writes devices and the per-device message logs.
type DeviceStore struct {
	pool *pgxpool.Pool
}

// NewDeviceStore returns a DeviceStore backed by pool.
func NewDeviceStore(pool *pgxpool.Pool) *DeviceStore {
	return &DeviceStore{pool: pool}
}

const deviceColumns = `id, tenant_id, role, coalesce(jid, ''), status, paired_at, cooldown_until, last_seen_at`

func scanDevice(row pgx.Row) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.TenantID, &d.Role, &d.JID, &d.Status, &d.PairedAt, &d.CooldownUntil, &d.LastSeenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrDeviceNotFound
	}
	return d, err
}

// Create adds an unlinked number slot for a tenant.
func (s *DeviceStore) Create(ctx context.Context, tenantID int64, role string) (Device, error) {
	return scanDevice(s.pool.QueryRow(ctx,
		`INSERT INTO devices (tenant_id, role) VALUES ($1, $2) RETURNING `+deviceColumns, tenantID, role))
}

// List returns a tenant's devices, oldest first.
func (s *DeviceStore) List(ctx context.Context, tenantID int64) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+deviceColumns+` FROM devices WHERE tenant_id = $1 ORDER BY id`, tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Device, error) { return scanDevice(r) })
}

// Get returns one device, scoped to its tenant.
func (s *DeviceStore) Get(ctx context.Context, tenantID, id int64) (Device, error) {
	return scanDevice(s.pool.QueryRow(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE tenant_id = $1 AND id = $2`, tenantID, id))
}

// Linked returns every device that has a linked number and was not logged
// out, across all tenants. The manager connects these on startup.
func (s *DeviceStore) Linked(ctx context.Context) ([]Device, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE jid IS NOT NULL AND status <> $1 ORDER BY id`, StatusLoggedOut)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Device, error) { return scanDevice(r) })
}

// SetStatus records a connection state change.
func (s *DeviceStore) SetStatus(ctx context.Context, id int64, status string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE devices SET status = $2,
		        last_seen_at = CASE WHEN $2 = 'connected' THEN now() ELSE last_seen_at END
		  WHERE id = $1`, id, status)
	return err
}

// SetPaired stores the JID of a freshly linked number and starts its cooldown.
func (s *DeviceStore) SetPaired(ctx context.Context, id int64, jid string, cooldown time.Duration) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE devices SET jid = $2, status = 'connected', paired_at = now(),
		        last_seen_at = now(), cooldown_until = now() + make_interval(secs => $3)
		  WHERE id = $1`, id, jid, cooldown.Seconds())
	return err
}

// AcquireLease claims the right to hold a device's connection for ttl. It
// succeeds when nobody holds the lease, it expired, or owner already holds it.
func (s *DeviceStore) AcquireLease(ctx context.Context, id int64, owner string, ttl time.Duration) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE devices SET lease_owner = $2, lease_expires_at = now() + make_interval(secs => $3)
		  WHERE id = $1 AND (lease_owner IS NULL OR lease_owner = $2 OR lease_expires_at < now())`,
		id, owner, ttl.Seconds())
	return tag.RowsAffected() == 1, err
}

// ReleaseLease gives up a lease owner holds.
func (s *DeviceStore) ReleaseLease(ctx context.Context, id int64, owner string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE devices SET lease_owner = NULL, lease_expires_at = NULL WHERE id = $1 AND lease_owner = $2`, id, owner)
	return err
}

// MarkProcessed records an incoming message id and reports whether it is new.
func (s *DeviceStore) MarkProcessed(ctx context.Context, deviceID int64, messageID string) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO processed_messages (device_id, message_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		deviceID, messageID)
	return tag.RowsAffected() == 1, err
}

// RecordBotMessage remembers that the bot sent messageID.
func (s *DeviceStore) RecordBotMessage(ctx context.Context, deviceID int64, messageID string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO bot_messages (device_id, message_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		deviceID, messageID)
	return err
}

// IsBotMessage reports whether the bot sent messageID.
func (s *DeviceStore) IsBotMessage(ctx context.Context, deviceID int64, messageID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM bot_messages WHERE device_id = $1 AND message_id = $2)`,
		deviceID, messageID).Scan(&ok)
	return ok, err
}

// PruneMessageLogs deletes processed and bot message ids older than age.
func (s *DeviceStore) PruneMessageLogs(ctx context.Context, age time.Duration) (int64, error) {
	var total int64
	for _, q := range []string{
		`DELETE FROM processed_messages WHERE received_at < now() - make_interval(secs => $1)`,
		`DELETE FROM bot_messages WHERE sent_at < now() - make_interval(secs => $1)`,
	} {
		tag, err := s.pool.Exec(ctx, q, age.Seconds())
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
	}
	return total, nil
}
