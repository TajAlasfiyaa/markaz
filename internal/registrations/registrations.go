// Package registrations is the review side of the bot: listing what
// students submitted, and approving or rejecting it. The decision reaches
// the student through a background job, so a click never waits on WhatsApp.
package registrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/TajAlasfiyaa/markaz/internal/bot"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

var (
	ErrNotFound = errors.New("registration not found")
	// ErrNotPending means the registration was already decided, or is
	// still being filled in.
	ErrNotPending = errors.New("registration is not pending review")
	// ErrNoChat means the bot has no conversation to send the decision to.
	ErrNoChat = errors.New("no chat for this registration")
)

// Statuses shown in the review list.
const (
	StatusPending  = "pending_review"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

// Summary is one row of the review list.
type Summary struct {
	ID          int64     `json:"id"`
	Number      int       `json:"number"`
	Status      string    `json:"status"`
	CourseID    int64     `json:"course_id"`
	CourseTitle string    `json:"course_title"`
	Name        string    `json:"name"`
	Phone       string    `json:"phone"`
	PriceShown  string    `json:"price_shown"`
	AmountSDG   string    `json:"amount_sdg"`
	CreatedAt   time.Time `json:"created_at"`
	// DuplicateReceipt is true when the receipt's bytes match another file
	// the center received: a reused or borrowed receipt.
	DuplicateReceipt bool `json:"duplicate_receipt"`
}

// Detail is everything a reviewer looks at.
type Detail struct {
	Summary
	Answers      []Answer   `json:"answers"`
	Receipts     []File     `json:"receipts"`
	RejectReason string     `json:"reject_reason"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	ReviewedBy   string     `json:"reviewed_by"`
}

// Answer is one registration field as the student filled it.
type Answer struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	File  *File  `json:"file,omitempty"`
}

// File is an uploaded file the dashboard can show.
type File struct {
	ID          int64  `json:"id"`
	ContentType string `json:"content_type"`
	Duplicate   bool   `json:"duplicate"`
}

// Filter narrows the review list.
type Filter struct {
	Status   string
	CourseID int64
	Query    string // name or phone
}

// FieldLister gives the labels for a tenant's registration fields.
// *bot.Store implements it.
type FieldLister interface {
	Fields(ctx context.Context, tenantID int64) ([]bot.Field, error)
}

// JobInserter queues work in the caller's transaction. River's client
// implements it.
type JobInserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

type Store struct {
	pool   *pgxpool.Pool
	fields FieldLister
	jobs   JobInserter
}

func NewStore(pool *pgxpool.Pool, fields FieldLister) *Store {
	return &Store{pool: pool, fields: fields}
}

// SetJobs connects the job queue. River's workers need this store, so the
// queue is wired after both exist.
func (s *Store) SetJobs(j JobInserter) { s.jobs = j }

// A receipt counts as a duplicate when another file of the tenant has the
// same bytes.
const duplicateReceipt = `EXISTS (SELECT 1 FROM files f JOIN files o
	  ON o.tenant_id = f.tenant_id AND o.sha256 = f.sha256 AND o.id <> f.id
	WHERE f.registration_id = r.id AND f.kind = 'receipt')`

const summaryColumns = `r.id, r.number, r.status, r.course_id, c.title,
	coalesce(nullif(r.data->>'full_name', ''), ct.display_name), ct.phone,
	r.price_shown, coalesce(trim_scale(r.amount_sdg)::text, ''), r.created_at, ` + duplicateReceipt

const summaryFrom = ` FROM registrations r
	JOIN courses c ON c.id = r.course_id
	JOIN contacts ct ON ct.id = r.contact_id`

func scanSummary(row pgx.Row) (Summary, error) {
	var s Summary
	err := row.Scan(&s.ID, &s.Number, &s.Status, &s.CourseID, &s.CourseTitle, &s.Name, &s.Phone,
		&s.PriceShown, &s.AmountSDG, &s.CreatedAt, &s.DuplicateReceipt)
	return s, err
}

// List returns registrations that reached review, newest first.
func (s *Store) List(ctx context.Context, tenantID int64, f Filter) ([]Summary, error) {
	q := strings.TrimSpace(f.Query)
	rows, err := s.pool.Query(ctx, `SELECT `+summaryColumns+summaryFrom+`
		WHERE r.tenant_id = $1
		  AND r.status IN ('pending_review', 'approved', 'rejected')
		  AND ($2 = '' OR r.status = $2)
		  AND ($3 = 0 OR r.course_id = $3)
		  AND ($4 = '' OR r.data->>'full_name' ILIKE '%' || $4 || '%' OR ct.display_name ILIKE '%' || $4 || '%'
		       OR ct.phone LIKE '%' || $4 || '%' OR r.number::text = $4)
		ORDER BY r.created_at DESC
		LIMIT 500`, tenantID, f.Status, f.CourseID, q)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Summary, error) { return scanSummary(r) })
}

// Counts returns how many registrations sit in each review status.
func (s *Store) Counts(ctx context.Context, tenantID int64) (map[string]int, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT status, count(*) FROM registrations
		  WHERE tenant_id = $1 AND status IN ('pending_review', 'approved', 'rejected')
		  GROUP BY status`, tenantID)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{StatusPending: 0, StatusApproved: 0, StatusRejected: 0}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		counts[status] = n
	}
	return counts, rows.Err()
}

// Get returns one registration with its answers and files.
func (s *Store) Get(ctx context.Context, tenantID, id int64) (Detail, error) {
	var d Detail
	var data []byte
	row := s.pool.QueryRow(ctx, `SELECT `+summaryColumns+`, r.data, r.reject_reason, r.reviewed_at, coalesce(u.email, '')`+
		summaryFrom+` LEFT JOIN users u ON u.id = r.reviewed_by
		WHERE r.tenant_id = $1 AND r.id = $2 AND r.status IN ('pending_review', 'approved', 'rejected')`, tenantID, id)
	err := row.Scan(&d.ID, &d.Number, &d.Status, &d.CourseID, &d.CourseTitle, &d.Name, &d.Phone,
		&d.PriceShown, &d.AmountSDG, &d.CreatedAt, &d.DuplicateReceipt,
		&data, &d.RejectReason, &d.ReviewedAt, &d.ReviewedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, err
	}

	files, err := s.files(ctx, tenantID, id)
	if err != nil {
		return Detail{}, err
	}
	var answers map[string]json.RawMessage
	if err := json.Unmarshal(data, &answers); err != nil {
		return Detail{}, err
	}
	fields, err := s.fields.Fields(ctx, tenantID)
	if err != nil {
		return Detail{}, err
	}
	// Answers in the center's field order, then any left from fields it
	// has since removed.
	seen := map[string]bool{}
	for _, f := range fields {
		if raw, ok := answers[f.Key]; ok {
			d.Answers = append(d.Answers, answerOf(f.Key, f.Label, f.Type, raw, files))
			seen[f.Key] = true
		}
	}
	for key, raw := range answers {
		if !seen[key] {
			d.Answers = append(d.Answers, answerOf(key, key, "", raw, files))
		}
	}
	for _, f := range files {
		if f.kind == "receipt" {
			d.Receipts = append(d.Receipts, f.File)
		}
	}
	return d, nil
}

type storedFile struct {
	File
	kind string
}

func (s *Store) files(ctx context.Context, tenantID, registrationID int64) ([]storedFile, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT f.id, f.content_type, f.kind,
		        EXISTS (SELECT 1 FROM files o WHERE o.tenant_id = f.tenant_id AND o.sha256 = f.sha256 AND o.id <> f.id)
		   FROM files f WHERE f.tenant_id = $1 AND f.registration_id = $2 ORDER BY f.id`, tenantID, registrationID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (storedFile, error) {
		var f storedFile
		err := r.Scan(&f.ID, &f.ContentType, &f.kind, &f.Duplicate)
		return f, err
	})
}

func answerOf(key, label, typ string, raw json.RawMessage, files []storedFile) Answer {
	a := Answer{Key: key, Label: label, Type: typ}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		a.Text = text
		return a
	}
	var ref struct {
		FileID int64 `json:"file_id"`
	}
	if json.Unmarshal(raw, &ref) == nil {
		for _, f := range files {
			if f.ID == ref.FileID {
				a.File = &f.File
			}
		}
	}
	return a
}

// Approve accepts a pending registration and queues the student's message.
func (s *Store) Approve(ctx context.Context, tenantID, id, userID int64) error {
	return s.decide(ctx, tenantID, id, userID, StatusApproved, "")
}

// Reject turns a pending registration down with a reason the student sees.
func (s *Store) Reject(ctx context.Context, tenantID, id, userID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	switch n := utf8.RuneCountInString(reason); {
	case n == 0:
		return validation.Check(map[string]string{"reason": "required"})
	case n > 500:
		return validation.Check(map[string]string{"reason": "too_long"})
	}
	return s.decide(ctx, tenantID, id, userID, StatusRejected, reason)
}

func (s *Store) decide(ctx context.Context, tenantID, id, userID int64, status, reason string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE registrations SET status = $3, reject_reason = $4, reviewed_by = $5, reviewed_at = now(), updated_at = now()
			  WHERE tenant_id = $1 AND id = $2 AND status = 'pending_review'`, tenantID, id, status, reason, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM registrations WHERE tenant_id = $1 AND id = $2)`,
				tenantID, id).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrNotFound
			}
			return ErrNotPending
		}
		_, err = s.jobs.InsertTx(ctx, tx, NotifyArgs{TenantID: tenantID, RegistrationID: id}, nil)
		return err
	})
}

// NotifyArgs asks for a decided registration's message to go to the student.
type NotifyArgs struct {
	TenantID       int64 `json:"tenant_id"`
	RegistrationID int64 `json:"registration_id"`
}

func (NotifyArgs) Kind() string { return "registration_decided" }

// InsertOpts keeps retrying for a day: a number can be offline for hours.
func (NotifyArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 12} }

// Message is a WhatsApp message to send for a decision.
type Message struct {
	DeviceID int64
	Chat     string
	Text     string
}

// DecisionMessage builds the message telling the student about the
// decision, sent from the number they registered through.
func (s *Store) DecisionMessage(ctx context.Context, tenantID, id int64) (Message, error) {
	var m Message
	var number int
	var status, reason, course, link, acceptText, rejectText string
	err := s.pool.QueryRow(ctx,
		`SELECT cv.device_id, ct.jid, r.number, r.status, r.reject_reason, c.title, c.students_group_link,
		        ts.accept_text, ts.reject_text
		   FROM registrations r
		   JOIN courses c ON c.id = r.course_id
		   JOIN contacts ct ON ct.id = r.contact_id
		   JOIN tenant_settings ts ON ts.tenant_id = r.tenant_id
		   JOIN LATERAL (SELECT device_id FROM conversations
		                  WHERE tenant_id = r.tenant_id AND contact_id = r.contact_id
		                  ORDER BY updated_at DESC LIMIT 1) cv ON true
		  WHERE r.tenant_id = $1 AND r.id = $2`, tenantID, id).
		Scan(&m.DeviceID, &m.Chat, &number, &status, &reason, &course, &link, &acceptText, &rejectText)
	if errors.Is(err, pgx.ErrNoRows) {
		return Message{}, ErrNoChat
	}
	if err != nil {
		return Message{}, err
	}
	switch status {
	case StatusApproved:
		m.Text = approvedText(acceptText, number, course, link)
	case StatusRejected:
		m.Text = rejectedText(rejectText, number, reason)
	default:
		return Message{}, fmt.Errorf("registration %d is %s, nothing to announce", id, status)
	}
	return m, nil
}

func approvedText(custom string, number int, course, link string) string {
	var b strings.Builder
	if custom = strings.TrimSpace(custom); custom != "" {
		b.WriteString(custom)
	} else {
		fmt.Fprintf(&b, "🎉 مبروك! اتقبل تسجيلك في *%s* (طلب رقم #%d).", course, number)
	}
	if link != "" {
		fmt.Fprintf(&b, "\n\nانضم لقروب الدارسين من هنا:\n%s", link)
	}
	return b.String()
}

func rejectedText(custom string, number int, reason string) string {
	var b strings.Builder
	if custom = strings.TrimSpace(custom); custom != "" {
		b.WriteString(custom)
	} else {
		fmt.Fprintf(&b, "معليش، ما قدرنا نقبل طلبك رقم #%d.", number)
	}
	fmt.Fprintf(&b, "\n\nالسبب: %s\n\nتقدر تسجّل من جديد من القائمة، أو اكتب 9 عشان يتواصل معاك موظف.", reason)
	return b.String()
}
