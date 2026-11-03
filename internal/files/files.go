// Package files stores what students send the bot: ID documents and
// payment receipts. Bytes live on disk; the files table holds the metadata.
package files

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// File kinds, as the files table allows them.
const (
	KindIDDocument = "id_document"
	KindReceipt    = "receipt"
	KindMedia      = "media"
	// KindSubscription is a center's receipt for paying the platform.
	KindSubscription = "subscription_receipt"
)

var extensions = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"application/pdf": ".pdf",
}

// Allowed reports whether a content type is one the bot keeps.
func Allowed(contentType string) bool {
	_, ok := extensions[contentType]
	return ok
}

// Store writes files under dir and records them in the database.
type Store struct {
	pool *pgxpool.Pool
	dir  string
}

func NewStore(pool *pgxpool.Pool, dir string) *Store { return &Store{pool: pool, dir: dir} }

// Saved describes a stored file.
type Saved struct {
	ID int64
	// Duplicate is true when the tenant already has a file with the same
	// bytes, e.g. a receipt sent for two registrations.
	Duplicate bool
}

// Save stores data, for a registration when registrationID is not 0. The
// file is written before the row, so a row always points at bytes that exist.
func (s *Store) Save(ctx context.Context, tenantID, registrationID int64, kind, contentType string, data []byte) (Saved, error) {
	ext, ok := extensions[contentType]
	if !ok {
		return Saved{}, fmt.Errorf("content type %q not allowed", contentType)
	}
	sum := sha256.Sum256(data)
	var rnd [12]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return Saved{}, err
	}
	key := filepath.ToSlash(filepath.Join(fmt.Sprint(tenantID), time.Now().UTC().Format("2006/01"), hex.EncodeToString(rnd[:])+ext))
	path := filepath.Join(s.dir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return Saved{}, err
	}
	if err := os.WriteFile(path, data, 0o640); err != nil {
		return Saved{}, err
	}

	var out Saved
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM files WHERE tenant_id = $1 AND sha256 = $2)`, tenantID, sum[:]).Scan(&out.Duplicate)
	if err != nil {
		return Saved{}, err
	}
	err = s.pool.QueryRow(ctx,
		`INSERT INTO files (tenant_id, registration_id, kind, storage_key, content_type, size_bytes, sha256)
		 VALUES ($1, nullif($2, 0), $3, $4, $5, $6, $7) RETURNING id`,
		tenantID, registrationID, kind, key, contentType, len(data), sum[:]).Scan(&out.ID)
	if err != nil {
		_ = os.Remove(path)
		return Saved{}, err
	}
	return out, nil
}

// ErrNotFound means the tenant has no such file.
var ErrNotFound = errors.New("file not found")

// Path returns where a tenant's file lives on disk, and its content type.
func (s *Store) Path(ctx context.Context, tenantID, id int64) (string, string, error) {
	var key, contentType string
	err := s.pool.QueryRow(ctx,
		`SELECT storage_key, content_type FROM files WHERE tenant_id = $1 AND id = $2`, tenantID, id).Scan(&key, &contentType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	return filepath.Join(s.dir, filepath.FromSlash(key)), contentType, nil
}

// SubscriptionReceiptPath finds a subscription receipt for the platform
// admin, who may open any tenant's but nothing else of theirs.
func (s *Store) SubscriptionReceiptPath(ctx context.Context, id int64) (string, string, error) {
	var key, contentType string
	err := s.pool.QueryRow(ctx,
		`SELECT storage_key, content_type FROM files WHERE id = $1 AND kind = 'subscription_receipt'`, id).Scan(&key, &contentType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	return filepath.Join(s.dir, filepath.FromSlash(key)), contentType, nil
}
