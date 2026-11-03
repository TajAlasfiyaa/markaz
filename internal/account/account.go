// Package account owns tenants (the centers), their users and login sessions.
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrNoSession          = errors.New("session not found or expired")
)

// MinPasswordLength is the shortest password accepted at signup.
const MinPasswordLength = 8

// Tenant status values.
const (
	TenantPending   = "pending"
	TenantActive    = "active"
	TenantSuspended = "suspended"
)

// User is a person who signs in to a dashboard.
type User struct {
	ID           int64
	TenantID     int64 // 0 for platform admins
	Email        string
	Role         string
	TenantName   string
	TenantStatus string
}

// SignupInput is what a center owner fills in to create an account.
type SignupInput struct {
	CenterName string
	OwnerPhone string
	Email      string
	Password   string
}

// ValidationError lists the fields that failed validation.
type ValidationError = validation.Error

// Validate trims the input and checks every field.
func (in *SignupInput) Validate() error {
	in.CenterName = strings.TrimSpace(in.CenterName)
	in.OwnerPhone = strings.TrimSpace(in.OwnerPhone)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))

	fields := map[string]string{}
	if in.CenterName == "" {
		fields["center_name"] = "required"
	}
	if in.OwnerPhone == "" {
		fields["owner_phone"] = "required"
	}
	if _, err := mail.ParseAddress(in.Email); err != nil || !strings.Contains(in.Email, "@") {
		fields["email"] = "invalid"
	}
	if utf8.RuneCountInString(in.Password) < MinPasswordLength {
		fields["password"] = fmt.Sprintf("at least %d characters", MinPasswordLength)
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// Store reads and writes accounts in Postgres.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewStore returns a Store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, now: time.Now}
}

// Signup creates a tenant, its settings row and its owner in one transaction.
// activate makes the tenant active straight away (used in development).
func (s *Store) Signup(ctx context.Context, in SignupInput, activate bool) (User, error) {
	if err := in.Validate(); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	status := TenantPending
	if activate {
		status = TenantActive
	}

	u := User{Email: in.Email, Role: "owner", TenantName: in.CenterName, TenantStatus: status}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`INSERT INTO tenants (name, owner_phone, status) VALUES ($1, $2, $3) RETURNING id`,
			in.CenterName, in.OwnerPhone, status).Scan(&u.TenantID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO tenant_settings (tenant_id) VALUES ($1)`, u.TenantID); err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`INSERT INTO users (tenant_id, email, password_hash, role) VALUES ($1, $2, $3, 'owner') RETURNING id`,
			u.TenantID, in.Email, string(hash)).Scan(&u.ID)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("signup: %w", err)
	}
	return u, nil
}

const userColumns = `u.id, coalesce(u.tenant_id, 0), u.email, u.role, coalesce(t.name, ''), coalesce(t.status, '')`

func scanUser(row pgx.Row, extra ...any) (User, error) {
	var u User
	dest := append([]any{&u.ID, &u.TenantID, &u.Email, &u.Role, &u.TenantName, &u.TenantStatus}, extra...)
	err := row.Scan(dest...)
	return u, err
}

// Authenticate checks an email and password and records the login time.
func (s *Store) Authenticate(ctx context.Context, email, password string) (User, error) {
	var hash string
	u, err := scanUser(s.pool.QueryRow(ctx,
		`SELECT `+userColumns+`, u.password_hash
		   FROM users u LEFT JOIN tenants t ON t.id = u.tenant_id
		  WHERE lower(u.email) = lower($1)`, strings.TrimSpace(email)), &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		// Compare against a dummy hash so a missing user takes as long as a wrong password.
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, ErrInvalidCredentials
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, u.ID); err != nil {
		return User{}, err
	}
	return u, nil
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("markaz-dummy-password"), bcrypt.DefaultCost)

// CreateSession starts a session for userID and returns its token. Only a
// hash of the token is stored.
func (s *Store) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	_, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hashToken(token), userID, s.now().Add(ttl))
	if err != nil {
		return "", err
	}
	return token, nil
}

// SessionUser returns the user a live session token belongs to.
func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx,
		`SELECT `+userColumns+`
		   FROM sessions s
		   JOIN users u ON u.id = s.user_id
		   LEFT JOIN tenants t ON t.id = u.tenant_id
		  WHERE s.token_hash = $1 AND s.expires_at > $2`, hashToken(token), s.now()))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	return u, err
}

// DeleteSession ends a session. Ending an unknown session is not an error.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token))
	return err
}

// DeleteExpiredSessions removes sessions past their expiry.
func (s *Store) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, s.now())
	return tag.RowsAffected(), err
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Role values.
const (
	RoleOwner      = "owner"
	RoleSuperadmin = "superadmin"
)

// CreateAdmin adds a platform admin, who belongs to no tenant.
func (s *Store) CreateAdmin(ctx context.Context, email, password string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fields := map[string]string{}
	if _, err := mail.ParseAddress(email); err != nil {
		fields["email"] = "invalid"
	}
	if utf8.RuneCountInString(password) < 12 {
		fields["password"] = "at least 12 characters"
	}
	if len(fields) > 0 {
		return User{}, &ValidationError{Fields: fields}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	u := User{Email: email, Role: RoleSuperadmin}
	err = s.pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, role) VALUES ($1, $2, 'superadmin') RETURNING id`,
		email, string(hash)).Scan(&u.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return User{}, ErrEmailTaken
	}
	return u, err
}
