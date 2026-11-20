// Package schedule sends a course's series of group messages, timed
// relative to the course start: reminders, opening and closing the group,
// and a last message pointing at the registration number. Moving the start
// date moves the whole series.
package schedule

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

var (
	ErrNotFound = errors.New("not found")
	// ErrNoTarget means the course has no group, or no start date, yet.
	ErrNoTarget = errors.New("course has no group or start date")
)

// Grace is how late a message may still go out, e.g. after the number
// reconnects. Past it the message is marked missed, for a person to resend.
const Grace = 2 * time.Hour

// Message statuses.
const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
	StatusMissed  = "missed"
)

// Group actions done with a message.
const (
	ActionNone  = "none"
	ActionOpen  = "open"
	ActionClose = "close"
)

// Message is one scheduled group message.
type Message struct {
	ID          int64      `json:"id"`
	OffsetDays  int        `json:"offset_days"`
	TimeOfDay   string     `json:"time_of_day"` // "HH:MM", Sudan time
	SendAt      time.Time  `json:"send_at"`
	Body        string     `json:"body"`
	GroupAction string     `json:"group_action"`
	Status      string     `json:"status"`
	SentAt      *time.Time `json:"sent_at"`
	Error       string     `json:"error"`
}

// MessageInput is what the dashboard edits.
type MessageInput struct {
	OffsetDays  int    `json:"offset_days"`
	TimeOfDay   string `json:"time_of_day"`
	Body        string `json:"body"`
	GroupAction string `json:"group_action"`
}

// Course is a course's schedule: where it posts and what.
type Course struct {
	CourseID int64     `json:"course_id"`
	Title    string    `json:"title"`
	StartsOn string    `json:"starts_on"`
	DeviceID int64     `json:"device_id"`
	GroupJID string    `json:"group_jid"`
	Messages []Message `json:"messages"`
}

// Due is a message ready to send, with what the sender needs.
type Due struct {
	Message
	TenantID   int64
	DeviceID   int64
	GroupJID   string
	GraceUntil time.Time
	// Allowed is false when the center is not active or its group
	// scheduling subscription has ended.
	Allowed bool
}

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const zone = "Africa/Khartoum"

// sendAtSQL computes a message's time from its course's start date.
const sendAtSQL = `(((c.starts_at AT TIME ZONE '` + zone + `')::date + m.offset_days + m.time_of_day) AT TIME ZONE '` + zone + `')`

const messageColumns = `m.id, m.offset_days, to_char(m.time_of_day, 'HH24:MI'), m.send_at, m.body, m.group_action,
	m.status, m.sent_at, m.error`

// Course returns a course's schedule.
func (s *Store) Course(ctx context.Context, tenantID, courseID int64) (Course, error) {
	var c Course
	err := s.pool.QueryRow(ctx,
		`SELECT id, title, coalesce(to_char(starts_at AT TIME ZONE '`+zone+`', 'YYYY-MM-DD'), ''),
		        coalesce(intro_device_id, 0), coalesce(intro_group_jid, '')
		   FROM courses WHERE tenant_id = $1 AND id = $2`, tenantID, courseID).
		Scan(&c.CourseID, &c.Title, &c.StartsOn, &c.DeviceID, &c.GroupJID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Course{}, ErrNotFound
	}
	if err != nil {
		return Course{}, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+messageColumns+` FROM scheduled_messages m WHERE m.tenant_id = $1 AND m.course_id = $2
		  ORDER BY m.send_at, m.id`, tenantID, courseID)
	if err != nil {
		return Course{}, err
	}
	c.Messages, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Message])
	return c, err
}

// SetTarget picks the group a course's series goes to, and the number that
// sends it. The group must be one the number was last seen in.
func (s *Store) SetTarget(ctx context.Context, tenantID, courseID, deviceID int64, groupJID string) error {
	var known bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM device_groups WHERE tenant_id = $1 AND device_id = $2 AND group_jid = $3)`,
		tenantID, deviceID, groupJID).Scan(&known)
	if err != nil {
		return err
	}
	if !known {
		return validation.Check(map[string]string{"group_jid": "unknown"})
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE courses SET intro_device_id = $3, intro_group_jid = $4 WHERE tenant_id = $1 AND id = $2`,
			tenantID, courseID, deviceID, groupJID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx,
			`UPDATE scheduled_messages SET device_id = $3, group_jid = $4
			  WHERE tenant_id = $1 AND course_id = $2 AND status = 'pending'`, tenantID, courseID, deviceID, groupJID)
		return err
	})
}

var timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func validate(in *MessageInput) error {
	in.Body = strings.TrimSpace(in.Body)
	if in.GroupAction == "" {
		in.GroupAction = ActionNone
	}
	fields := map[string]string{}
	if in.OffsetDays < -30 || in.OffsetDays > 90 {
		fields["offset_days"] = "invalid"
	}
	if !timeRe.MatchString(in.TimeOfDay) {
		fields["time_of_day"] = "invalid"
	}
	switch n := utf8.RuneCountInString(in.Body); {
	case n == 0:
		fields["body"] = "required"
	case n > 4000:
		fields["body"] = "too_long"
	}
	if in.GroupAction != ActionNone && in.GroupAction != ActionOpen && in.GroupAction != ActionClose {
		fields["group_action"] = "invalid"
	}
	return validation.Check(fields)
}

// AddMessage adds a message to a course's series. The course needs a group
// and a start date first.
func (s *Store) AddMessage(ctx context.Context, tenantID, courseID int64, in MessageInput) (Message, error) {
	if err := validate(&in); err != nil {
		return Message{}, err
	}
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO scheduled_messages (tenant_id, course_id, device_id, group_jid, offset_days, time_of_day,
		                                 send_at, grace_until, body, group_action)
		 SELECT c.tenant_id, c.id, c.intro_device_id, c.intro_group_jid, m.offset_days, m.time_of_day,
		        `+sendAtSQL+`, `+sendAtSQL+` + $7::interval, $5, $6
		   FROM courses c, (SELECT $3::integer AS offset_days, $4::time AS time_of_day) m
		  WHERE c.tenant_id = $1 AND c.id = $2
		    AND c.intro_device_id IS NOT NULL AND c.intro_group_jid IS NOT NULL AND c.starts_at IS NOT NULL
		 RETURNING id`,
		tenantID, courseID, in.OffsetDays, in.TimeOfDay, in.Body, in.GroupAction, Grace).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Message{}, s.whyNoTarget(ctx, tenantID, courseID)
	}
	if err != nil {
		return Message{}, err
	}
	return s.message(ctx, tenantID, id)
}

func (s *Store) whyNoTarget(ctx context.Context, tenantID, courseID int64) error {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM courses WHERE tenant_id = $1 AND id = $2)`,
		tenantID, courseID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return ErrNoTarget
}

func (s *Store) message(ctx context.Context, tenantID, id int64) (Message, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+messageColumns+` FROM scheduled_messages m WHERE m.tenant_id = $1 AND m.id = $2`, tenantID, id)
	if err != nil {
		return Message{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Message])
	if errors.Is(err, pgx.ErrNoRows) {
		return Message{}, ErrNotFound
	}
	return m, err
}

// UpdateMessage edits a message that has not gone out. An edited failed or
// missed message is pending again at its new time.
func (s *Store) UpdateMessage(ctx context.Context, tenantID, id int64, in MessageInput) (Message, error) {
	if err := validate(&in); err != nil {
		return Message{}, err
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE scheduled_messages m SET offset_days = $3, time_of_day = $4::time, body = $5, group_action = $6,
		        status = 'pending', error = '',
		        send_at = (((c.starts_at AT TIME ZONE '`+zone+`')::date + $3::integer + $4::time) AT TIME ZONE '`+zone+`'),
		        grace_until = (((c.starts_at AT TIME ZONE '`+zone+`')::date + $3::integer + $4::time) AT TIME ZONE '`+zone+`') + $7::interval
		   FROM courses c
		  WHERE m.tenant_id = $1 AND m.id = $2 AND c.id = m.course_id AND m.status <> 'sent' AND c.starts_at IS NOT NULL`,
		tenantID, id, in.OffsetDays, in.TimeOfDay, in.Body, in.GroupAction, Grace)
	if err != nil {
		return Message{}, err
	}
	if tag.RowsAffected() == 0 {
		return Message{}, ErrNotFound
	}
	return s.message(ctx, tenantID, id)
}

// DeleteMessage removes a message from the series.
func (s *Store) DeleteMessage(ctx context.Context, tenantID, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM scheduled_messages WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Resend sends a failed or missed message now.
func (s *Store) Resend(ctx context.Context, tenantID, id int64, now time.Time) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE scheduled_messages SET status = 'pending', error = '', send_at = $3, grace_until = $3::timestamptz + $4::interval
		  WHERE tenant_id = $1 AND id = $2 AND status IN ('failed', 'missed')`, tenantID, id, now, Grace)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Reschedule moves a course's pending messages after its start date changed.
func (s *Store) Reschedule(ctx context.Context, tenantID, courseID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE scheduled_messages m SET send_at = `+sendAtSQL+`, grace_until = `+sendAtSQL+` + $3::interval
		   FROM courses c
		  WHERE m.tenant_id = $1 AND m.course_id = $2 AND c.id = m.course_id
		    AND m.status = 'pending' AND c.starts_at IS NOT NULL`, tenantID, courseID, Grace)
	return err
}

// ApplyDefault fills an empty series with the ready-made one, pointing the
// last message at the center's registration number.
func (s *Store) ApplyDefault(ctx context.Context, tenantID, courseID int64) ([]Message, error) {
	c, err := s.Course(ctx, tenantID, courseID)
	if err != nil {
		return nil, err
	}
	if len(c.Messages) > 0 {
		return nil, validation.Check(map[string]string{"messages": "not_empty"})
	}
	var phone string
	err = s.pool.QueryRow(ctx,
		`SELECT split_part(split_part(jid, '@', 1), ':', 1) FROM devices
		  WHERE tenant_id = $1 AND role = 'registration' AND jid IS NOT NULL ORDER BY id LIMIT 1`, tenantID).Scan(&phone)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	link := "[رابط رقم التسجيل]"
	if phone != "" {
		link = "https://wa.me/" + phone
	}
	var out []Message
	for _, in := range defaultSeries(c.Title, link) {
		m, err := s.AddMessage(ctx, tenantID, courseID, in)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func defaultSeries(course, link string) []MessageInput {
	return []MessageInput{
		{OffsetDays: -1, TimeOfDay: "20:00", GroupAction: ActionNone, Body: fmt.Sprintf(
			"📣 تذكير\nبكرة إن شاء الله بتبدأ *%s*.\nجهّز نفسك، وبنرسل تفاصيل اليوم الأول هنا الصباح.", course)},
		{OffsetDays: 0, TimeOfDay: "09:00", GroupAction: ActionOpen, Body: fmt.Sprintf(
			"صباح الخير 🌞\nاليوم أول يوم في *%s*.\n\n[اكتب هنا تفاصيل اليوم الأول: الموعد، الرابط، المطلوب]\n\nالقروب مفتوح هسع للأسئلة.", course)},
		{OffsetDays: 0, TimeOfDay: "11:00", GroupAction: ActionClose, Body: "شكراً على مشاركتكم 🙏\nالقروب حيتقفل هسع، ونرجع نفتحه في الموعد الجاي."},
		{OffsetDays: 1, TimeOfDay: "10:00", GroupAction: ActionNone, Body: fmt.Sprintf(
			"لو دايرين تكمّلوا في *%s*، سجّلوا من هنا وبنرد عليكم طوالي:\n%s", course, link)},
	}
}

// DueIDs lists pending messages whose time has come, for every tenant.
func (s *Store) DueIDs(ctx context.Context, now time.Time) ([]DueKey, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, send_at FROM scheduled_messages WHERE status = 'pending' AND send_at <= $1 ORDER BY send_at LIMIT 500`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DueKey])
}

// DueKey names one send of a message: a resend moves send_at, which makes
// it a new send.
type DueKey struct {
	ID     int64
	SendAt time.Time
}

// Load returns a message for sending, or ErrNotFound when it is no longer
// pending at sendAt (sent, edited or deleted since it was queued).
func (s *Store) Load(ctx context.Context, id int64, sendAt time.Time) (Due, error) {
	var d Due
	err := s.pool.QueryRow(ctx,
		`SELECT `+messageColumns+`, m.tenant_id, m.device_id, m.group_jid, m.grace_until,
		        t.status = 'active' AND EXISTS (SELECT 1 FROM entitlements e
		             WHERE e.tenant_id = m.tenant_id AND e.module = 'group_schedule' AND e.starts_at <= now() AND e.expires_at > now())
		   FROM scheduled_messages m JOIN tenants t ON t.id = m.tenant_id
		  WHERE m.id = $1 AND m.status = 'pending' AND m.send_at = $2`, id, sendAt).
		Scan(&d.ID, &d.OffsetDays, &d.TimeOfDay, &d.SendAt, &d.Body, &d.GroupAction, &d.Status, &d.SentAt, &d.Error,
			&d.TenantID, &d.DeviceID, &d.GroupJID, &d.GraceUntil, &d.Allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Due{}, ErrNotFound
	}
	return d, err
}

// Finish records how a send ended: sent, failed with reason, or missed.
func (s *Store) Finish(ctx context.Context, id int64, status, reason string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE scheduled_messages SET status = $2, error = $3,
		        sent_at = CASE WHEN $2 = 'sent' THEN now() ELSE sent_at END
		  WHERE id = $1 AND status = 'pending'`, id, status, reason)
	return err
}

// Upcoming counts a tenant's messages still to send.
func (s *Store) Upcoming(ctx context.Context, tenantID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM scheduled_messages WHERE tenant_id = $1 AND status = 'pending'`, tenantID).Scan(&n)
	return n, err
}
