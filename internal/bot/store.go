package bot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

// Bot modes, as tenant_settings.bot_mode stores them.
const (
	ModeOff  = "off"
	ModeTest = "test"
	ModeOn   = "on"
)

// Conversation states, as the conversations table allows them.
const (
	stateIdle     = "idle"
	stateBrowsing = "browsing"
	stateFields   = "collecting"
	stateReceipt  = "awaiting_receipt"
	stateDone     = "done"
)

const (
	pauseAskedHuman   = "asked_human"
	pauseStaffReplied = "staff_replied"
)

// Settings is how a center configured its bot.
type Settings struct {
	CenterName string
	Welcome    string
	FAQ        []FAQ
	HumanPause time.Duration
	TTL        time.Duration
	Mode       string
	TestPhones []string
	AcceptText string
	RejectText string
	// AlertPhones get WhatsApp alerts. When empty, OwnerPhone does.
	AlertPhones []string
	OwnerPhone  string
	// Subscribed is true while the center is active and its bot
	// subscription runs; until then the bot answers nobody.
	Subscribed        bool
	SubscriptionUntil *time.Time
}

// AlertTargets returns the numbers that get alerts, in WhatsApp's form.
func (st Settings) AlertTargets() []string {
	if len(st.AlertPhones) > 0 {
		return st.AlertPhones
	}
	if p, ok := NormalizePhone(st.OwnerPhone); ok {
		return []string{p}
	}
	return nil
}

// Input returns st as the dashboard edits it, with a preview of the
// bot's first reply.
func (st Settings) Input() SettingsInput {
	return SettingsInput{
		Mode: st.Mode, TestPhones: st.TestPhones, AlertPhones: st.AlertPhones, OwnerPhone: st.OwnerPhone,
		Subscribed: st.Subscribed, SubscriptionUntil: st.SubscriptionUntil,
		Welcome: st.Welcome, FAQ: st.FAQ,
		AcceptText: st.AcceptText, RejectText: st.RejectText,
		HumanPauseHours: int(st.HumanPause / time.Hour), TTLMinutes: int(st.TTL / time.Minute),
		Preview: welcomeText(st) + "\n\n" + menuText(st),
	}
}

// FAQ is one question the bot can answer from the menu.
type FAQ struct {
	Q string `json:"q"`
	A string `json:"a"`
}

// Field is one thing the bot asks a student for while registering.
type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"` // "text", "image" or "file" (image or PDF)
}

// defaultFields apply until a center sets its own.
var defaultFields = []Field{
	{Key: "full_name", Label: "الاسم الكامل (رباعي)", Type: "text"},
	{Key: "id_document", Label: "صورة إثبات الشخصية (بطاقة أو جواز)", Type: "image"},
}

type conversation struct {
	ID             int64
	State          string
	Step           string
	RegistrationID int64 // 0 when none
	ExpiresAt      *time.Time
	PausedUntil    *time.Time
	PauseReason    string
}

type registration struct {
	ID        int64
	Number    int
	CourseID  int64
	AmountSDG string
	Status    string
}

// Store holds the bot's SQL. Every method is scoped to a tenant.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Settings returns a tenant's bot configuration.
func (s *Store) Settings(ctx context.Context, tenantID int64) (Settings, error) {
	var st Settings
	var faq []byte
	var pauseHours, ttlMinutes int
	var subscribed *bool // NULL when no subscription was ever granted
	err := s.pool.QueryRow(ctx,
		`SELECT t.name, ts.welcome_text, ts.faq, ts.human_pause_hours, ts.conversation_ttl_minutes, ts.bot_mode, ts.test_phones,
		        ts.accept_text, ts.reject_text, ts.alert_phones, t.owner_phone,
		        t.status = 'active' AND sub.until > now(), sub.until
		   FROM tenants t JOIN tenant_settings ts ON ts.tenant_id = t.id
		   LEFT JOIN LATERAL (SELECT max(expires_at) AS until FROM entitlements
		                       WHERE tenant_id = t.id AND module = 'auto_reply' AND starts_at <= now()) sub ON true
		  WHERE t.id = $1`, tenantID).
		Scan(&st.CenterName, &st.Welcome, &faq, &pauseHours, &ttlMinutes, &st.Mode, &st.TestPhones,
			&st.AcceptText, &st.RejectText, &st.AlertPhones, &st.OwnerPhone, &subscribed, &st.SubscriptionUntil)
	if err != nil {
		return Settings{}, err
	}
	if err := json.Unmarshal(faq, &st.FAQ); err != nil {
		return Settings{}, err
	}
	st.HumanPause = time.Duration(pauseHours) * time.Hour
	st.TTL = time.Duration(ttlMinutes) * time.Minute
	st.Subscribed = subscribed != nil && *subscribed
	return st, nil
}

// SettingsInput is what the dashboard edits. Zero timings mean the defaults.
type SettingsInput struct {
	Mode            string   `json:"mode"`
	TestPhones      []string `json:"test_phones"`
	AlertPhones     []string `json:"alert_phones"`
	Welcome         string   `json:"welcome_text"`
	FAQ             []FAQ    `json:"faq"`
	AcceptText      string   `json:"accept_text"`
	RejectText      string   `json:"reject_text"`
	HumanPauseHours int      `json:"human_pause_hours"`
	TTLMinutes      int      `json:"conversation_ttl_minutes"`
	// Output only: the bot's first reply as a student sees it, and the
	// signup number alerts fall back to.
	Preview           string     `json:"preview"`
	OwnerPhone        string     `json:"owner_phone"`
	Subscribed        bool       `json:"subscribed"`
	SubscriptionUntil *time.Time `json:"subscription_until"`
}

// Limits on what a center can configure.
const (
	maxFAQ            = 8 // one keypad digit each; 9 is "talk to a person"
	defaultPauseHours = 12
	defaultTTLMinutes = 120
)

// UpdateSettings validates and saves in. Phones are stored in international
// form, the way WhatsApp reports senders.
func (s *Store) UpdateSettings(ctx context.Context, tenantID int64, in SettingsInput) (SettingsInput, error) {
	fields := map[string]string{}
	if in.Mode != ModeOff && in.Mode != ModeTest && in.Mode != ModeOn {
		fields["mode"] = "invalid"
	}
	phones := normalizePhones(in.TestPhones, "test_phones", fields)
	alertPhones := normalizePhones(in.AlertPhones, "alert_phones", fields)
	if len(alertPhones) > 3 {
		fields["alert_phones"] = "too_many"
	}
	if in.Mode == ModeTest && len(phones) == 0 && fields["test_phones"] == "" {
		fields["test_phones"] = "required"
	}
	for name, text := range map[string]*string{"welcome_text": &in.Welcome, "accept_text": &in.AcceptText, "reject_text": &in.RejectText} {
		*text = strings.TrimSpace(*text)
		if utf8.RuneCountInString(*text) > 1000 {
			fields[name] = "too_long"
		}
	}
	faq := make([]FAQ, 0, len(in.FAQ))
	for _, f := range in.FAQ {
		f.Q, f.A = strings.TrimSpace(f.Q), strings.TrimSpace(f.A)
		switch {
		case f.Q == "" && f.A == "":
			continue
		case f.Q == "" || f.A == "":
			fields["faq"] = "incomplete"
		case utf8.RuneCountInString(f.Q) > 200 || utf8.RuneCountInString(f.A) > 1500:
			fields["faq"] = "too_long"
		}
		faq = append(faq, f)
	}
	if len(faq) > maxFAQ {
		fields["faq"] = "too_many"
	}
	if in.HumanPauseHours == 0 {
		in.HumanPauseHours = defaultPauseHours
	}
	if in.HumanPauseHours < 1 || in.HumanPauseHours > 72 {
		fields["human_pause_hours"] = "invalid"
	}
	if in.TTLMinutes == 0 {
		in.TTLMinutes = defaultTTLMinutes
	}
	if in.TTLMinutes < 30 || in.TTLMinutes > 24*60 {
		fields["conversation_ttl_minutes"] = "invalid"
	}
	if err := validation.Check(fields); err != nil {
		return SettingsInput{}, err
	}
	in.TestPhones, in.AlertPhones, in.FAQ = phones, alertPhones, faq
	rawFAQ, err := json.Marshal(faq)
	if err != nil {
		return SettingsInput{}, err
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE tenant_settings SET bot_mode = $2, test_phones = $3, welcome_text = $4, faq = $5,
		        accept_text = $6, reject_text = $7, human_pause_hours = $8, conversation_ttl_minutes = $9,
		        alert_phones = $10
		  WHERE tenant_id = $1`,
		tenantID, in.Mode, in.TestPhones, in.Welcome, rawFAQ, in.AcceptText, in.RejectText, in.HumanPauseHours, in.TTLMinutes,
		in.AlertPhones)
	if err != nil {
		return SettingsInput{}, err
	}
	st, err := s.Settings(ctx, tenantID)
	if err != nil {
		return SettingsInput{}, err
	}
	return st.Input(), nil
}

// normalizePhones cleans a list of numbers, dropping blanks and repeats. A
// bad number or more than ten marks field in errs.
func normalizePhones(raw []string, field string, errs map[string]string) []string {
	phones := make([]string, 0, len(raw))
	for _, p := range raw {
		if strings.TrimSpace(p) == "" {
			continue
		}
		n, ok := NormalizePhone(p)
		if !ok {
			errs[field] = "invalid"
			continue
		}
		if !slices.Contains(phones, n) {
			phones = append(phones, n)
		}
	}
	if len(phones) > 10 {
		errs[field] = "too_many"
	}
	return phones
}

// NormalizePhone turns a number as people write it in Sudan ("0912 345 678",
// "+249912345678", "00249…") into WhatsApp's form, "249912345678".
func NormalizePhone(raw string) (string, bool) {
	var d strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			d.WriteRune(r)
		case r >= '٠' && r <= '٩':
			d.WriteRune('0' + (r - '٠'))
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return "", false
		}
	}
	n := d.String()
	switch {
	case strings.HasPrefix(n, "00"):
		n = n[2:]
	case strings.HasPrefix(n, "0") && len(n) == 10:
		n = "249" + n[1:]
	}
	return n, len(n) >= 10 && len(n) <= 15 && n[0] != '0'
}

// Fields lists what a tenant asks students for, in order.
func (s *Store) Fields(ctx context.Context, tenantID int64) ([]Field, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT key, label, type FROM registration_fields WHERE tenant_id = $1 ORDER BY sort_order, id`, tenantID)
	if err != nil {
		return nil, err
	}
	fields, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Field])
	if err != nil || len(fields) > 0 {
		return fields, err
	}
	return defaultFields, nil
}

func (s *Store) upsertContact(ctx context.Context, tenantID int64, jid, phone, name string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO contacts (tenant_id, jid, phone, display_name) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (tenant_id, jid) DO UPDATE
		    SET phone = CASE WHEN excluded.phone <> '' THEN excluded.phone ELSE contacts.phone END,
		        display_name = CASE WHEN excluded.display_name <> '' THEN excluded.display_name ELSE contacts.display_name END
		 RETURNING id`, tenantID, jid, phone, name).Scan(&id)
	return id, err
}

func (s *Store) contactByJID(ctx context.Context, tenantID int64, jid string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM contacts WHERE tenant_id = $1 AND jid = $2`, tenantID, jid).Scan(&id)
	return id, err
}

// conversation returns the chat's state, creating it on first contact.
func (s *Store) conversation(ctx context.Context, tenantID, deviceID, contactID int64) (conversation, error) {
	var c conversation
	err := s.pool.QueryRow(ctx,
		`INSERT INTO conversations (tenant_id, device_id, contact_id) VALUES ($1, $2, $3)
		 ON CONFLICT (device_id, contact_id) DO UPDATE SET updated_at = conversations.updated_at
		 RETURNING id, state, step, coalesce(registration_id, 0), expires_at, paused_until, coalesce(pause_reason, '')`,
		tenantID, deviceID, contactID).
		Scan(&c.ID, &c.State, &c.Step, &c.RegistrationID, &c.ExpiresAt, &c.PausedUntil, &c.PauseReason)
	return c, err
}

func (s *Store) saveConversation(ctx context.Context, c conversation) error {
	var reg *int64
	if c.RegistrationID != 0 {
		reg = &c.RegistrationID
	}
	var reason *string
	if c.PauseReason != "" {
		reason = &c.PauseReason
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE conversations SET state = $2, step = $3, registration_id = $4, expires_at = $5,
		        paused_until = $6, pause_reason = $7, updated_at = now()
		  WHERE id = $1`, c.ID, c.State, c.Step, reg, c.ExpiresAt, c.PausedUntil, reason)
	return err
}

// startRegistration numbers a new registration and fixes its price.
func (s *Store) startRegistration(ctx context.Context, tenantID, courseID, contactID int64, priceShown, amountSDG string) (registration, error) {
	r := registration{CourseID: courseID, AmountSDG: amountSDG, Status: "collecting"}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`UPDATE tenants SET registration_seq = registration_seq + 1 WHERE id = $1 RETURNING registration_seq`,
			tenantID).Scan(&r.Number); err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`INSERT INTO registrations (tenant_id, number, course_id, contact_id, price_shown, amount_sdg)
			 VALUES ($1, $2, $3, $4, $5, $6::numeric) RETURNING id`,
			tenantID, r.Number, courseID, contactID, priceShown, amountSDG).Scan(&r.ID)
	})
	return r, err
}

func (s *Store) registration(ctx context.Context, tenantID, id int64) (registration, error) {
	var r registration
	err := s.pool.QueryRow(ctx,
		`SELECT id, number, course_id, trim_scale(amount_sdg)::text, status FROM registrations
		  WHERE tenant_id = $1 AND id = $2`, tenantID, id).Scan(&r.ID, &r.Number, &r.CourseID, &r.AmountSDG, &r.Status)
	return r, err
}

// setAnswer stores one field's answer: a string, or {"file_id": n}.
func (s *Store) setAnswer(ctx context.Context, tenantID, id int64, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE registrations SET data = jsonb_set(data, ARRAY[$3::text], $4::jsonb), updated_at = now()
		  WHERE tenant_id = $1 AND id = $2`, tenantID, id, key, raw)
	return err
}

func (s *Store) setRegistrationStatus(ctx context.Context, tenantID, id int64, status string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE registrations SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`, tenantID, id, status)
	return err
}

// abandon marks an unfinished registration as given up.
func (s *Store) abandon(ctx context.Context, tenantID, id int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE registrations SET status = 'abandoned', updated_at = now()
		  WHERE tenant_id = $1 AND id = $2 AND status = 'collecting'`, tenantID, id)
	return err
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Paused is a chat the bot stepped out of.
type Paused struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Phone       string    `json:"phone"`
	Reason      string    `json:"reason"` // "asked_human" or "staff_replied"
	PausedUntil time.Time `json:"paused_until"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PausedChats lists the chats where the bot is silent at now, the ones
// waiting longest first.
func (s *Store) PausedChats(ctx context.Context, tenantID int64, now time.Time) ([]Paused, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT cv.id, ct.display_name, ct.phone, cv.pause_reason, cv.paused_until, cv.updated_at
		   FROM conversations cv JOIN contacts ct ON ct.id = cv.contact_id
		  WHERE cv.tenant_id = $1 AND cv.paused_until > $2
		  ORDER BY cv.updated_at`, tenantID, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Paused])
}

// ErrNotFound means the tenant has no such conversation.
var ErrNotFound = errors.New("conversation not found")

// Resume lets the bot answer a paused chat again from the next message.
func (s *Store) Resume(ctx context.Context, tenantID, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE conversations SET paused_until = NULL, pause_reason = NULL, updated_at = now()
		  WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

var fieldKeyRe = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// SetFields replaces what the bot asks students for. A field keeps its key
// across edits, so answers already given stay matched to their label; new
// fields get a fresh key.
func (s *Store) SetFields(ctx context.Context, tenantID int64, fields []Field) ([]Field, error) {
	errs := map[string]string{}
	switch {
	case len(fields) == 0:
		errs["fields"] = "required"
	case len(fields) > 10:
		errs["fields"] = "too_many"
	}
	seen := map[string]bool{}
	for i := range fields {
		f := &fields[i]
		f.Label = strings.TrimSpace(f.Label)
		if n := utf8.RuneCountInString(f.Label); n == 0 || n > 100 {
			errs["fields"] = "label"
		}
		if f.Type != "text" && f.Type != "image" && f.Type != "file" {
			errs["fields"] = "type"
		}
		if !fieldKeyRe.MatchString(f.Key) || seen[f.Key] {
			var b [4]byte
			if _, err := rand.Read(b[:]); err != nil {
				return nil, err
			}
			f.Key = "field_" + hex.EncodeToString(b[:])
		}
		seen[f.Key] = true
	}
	if err := validation.Check(errs); err != nil {
		return nil, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM registration_fields WHERE tenant_id = $1`, tenantID); err != nil {
			return err
		}
		for i, f := range fields {
			if _, err := tx.Exec(ctx,
				`INSERT INTO registration_fields (tenant_id, key, label, type, sort_order) VALUES ($1, $2, $3, $4, $5)`,
				tenantID, f.Key, f.Label, f.Type, i); err != nil {
				return err
			}
		}
		return nil
	})
	return fields, err
}
