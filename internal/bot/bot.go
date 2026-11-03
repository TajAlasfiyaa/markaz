// Package bot is the registration bot: it answers students on a center's
// registration number, walks them through choosing a course, collects their
// details and payment receipt, and hands the result to the review list.
package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

// Messenger is the WhatsApp side the bot talks through. *wa.Manager
// implements it.
type Messenger interface {
	SendText(ctx context.Context, deviceID int64, to, text string) (string, error)
	DownloadMedia(ctx context.Context, msg wa.Inbound) ([]byte, error)
	MarkRead(ctx context.Context, msg wa.Inbound) error
}

// Alert is a WhatsApp message for the center's own staff.
type Alert struct {
	TenantID int64
	DeviceID int64 // the number that sends it
	Kind     string
	Phones   []string
	Text     string
}

// Alerter queues alerts to send in the background.
type Alerter interface {
	Alert(ctx context.Context, a Alert) error
}

// Alert kinds, as notifications.kind stores them.
const (
	AlertNewRegistration = "new_registration"
	AlertAskedHuman      = "asked_human"
)

// Bot implements wa.Handler.
type Bot struct {
	store     *Store
	catalog   *catalog.Store
	files     *files.Store
	out       Messenger
	alerts    Alerter
	publicURL string
	log       *slog.Logger
	now       func() time.Time

	mu    sync.Mutex
	chats map[string]chan func()
}

// New builds the bot. publicURL is the dashboard's address, for alert links.
func New(store *Store, cat *catalog.Store, fs *files.Store, publicURL string, log *slog.Logger) *Bot {
	return &Bot{store: store, catalog: cat, files: fs, publicURL: publicURL, log: log, now: time.Now, chats: map[string]chan func(){}}
}

// SetMessenger connects the bot to WhatsApp. The manager needs the bot as
// its handler, so it is wired after both exist.
func (b *Bot) SetMessenger(m Messenger) { b.out = m }

// SetAlerter connects the job queue that delivers staff alerts.
func (b *Bot) SetAlerter(a Alerter) { b.alerts = a }

// HandleInbound queues a student's message. It returns at once: answering
// waits on typing delays, which must not hold up the WhatsApp connection.
func (b *Bot) HandleInbound(_ context.Context, msg wa.Inbound) {
	if msg.IsGroup || msg.DeviceRole != wa.RoleRegistration {
		return
	}
	b.enqueue(chatKey(msg.DeviceID, msg.Chat), func() { b.handle(msg) })
}

// HandleStaffReply steps the bot aside in a chat a person answered from the
// phone.
func (b *Bot) HandleStaffReply(_ context.Context, tenantID, deviceID int64, chat string) {
	b.enqueue(chatKey(deviceID, chat), func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := b.pauseForStaff(ctx, tenantID, deviceID, chat); err != nil {
			b.log.Warn("pause for staff reply", "tenant", tenantID, "device", deviceID, "err", err)
		}
	})
}

func chatKey(deviceID int64, chat string) string { return strconv.FormatInt(deviceID, 10) + "/" + chat }

// enqueue runs work for one chat in order, one at a time, so two quick
// messages from a student never race over the same conversation.
func (b *Bot) enqueue(key string, work func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch, ok := b.chats[key]
	if !ok {
		ch = make(chan func(), 32)
		b.chats[key] = ch
		go b.drain(key, ch)
	}
	select {
	case ch <- work:
	default:
		b.log.Warn("chat queue full, dropping message", "chat", key)
	}
}

func (b *Bot) drain(key string, ch chan func()) {
	idle := time.NewTimer(time.Minute)
	defer idle.Stop()
	for {
		select {
		case work := <-ch:
			work()
			idle.Reset(time.Minute)
		case <-idle.C:
			b.mu.Lock()
			if len(ch) == 0 {
				delete(b.chats, key)
				b.mu.Unlock()
				return
			}
			b.mu.Unlock()
			idle.Reset(time.Minute)
		}
	}
}

func (b *Bot) pauseForStaff(ctx context.Context, tenantID, deviceID int64, chat string) error {
	contactID, err := b.store.contactByJID(ctx, tenantID, chat)
	if isNoRows(err) {
		return nil // the bot never spoke to this chat
	}
	if err != nil {
		return err
	}
	st, err := b.store.Settings(ctx, tenantID)
	if err != nil {
		return err
	}
	c, err := b.store.conversation(ctx, tenantID, deviceID, contactID)
	if err != nil {
		return err
	}
	until := b.now().Add(st.HumanPause)
	c.PausedUntil, c.PauseReason = &until, pauseStaffReplied
	return b.store.saveConversation(ctx, c)
}

// turn is one incoming message being answered.
type turn struct {
	b       *Bot
	ctx     context.Context
	msg     wa.Inbound
	st      Settings
	contact int64
	c       conversation
}

func (b *Bot) handle(msg wa.Inbound) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	log := b.log.With("tenant", msg.TenantID, "device", msg.DeviceID, "message", msg.MessageID)

	st, err := b.store.Settings(ctx, msg.TenantID)
	if err != nil {
		log.Error("load bot settings", "err", err)
		return
	}
	if !answers(st, msg.Phone) {
		return
	}
	contact, err := b.store.upsertContact(ctx, msg.TenantID, msg.Chat, msg.Phone, msg.PushName)
	if err != nil {
		log.Error("save contact", "err", err)
		return
	}
	c, err := b.store.conversation(ctx, msg.TenantID, msg.DeviceID, contact)
	if err != nil {
		log.Error("load conversation", "err", err)
		return
	}
	t := &turn{b: b, ctx: ctx, msg: msg, st: st, contact: contact, c: c}
	if err := t.run(); err != nil {
		log.Error("answer message", "err", err)
		return
	}
	if err := b.store.saveConversation(ctx, t.c); err != nil {
		log.Error("save conversation", "err", err)
	}
}

// answers reports whether the bot replies to phone under st's mode.
func answers(st Settings, phone string) bool {
	if !st.Subscribed {
		return false
	}
	// The center's own alert numbers are staff, not students.
	if phone != "" && slices.Contains(st.AlertTargets(), phone) {
		return false
	}
	switch st.Mode {
	case ModeOn:
		return true
	case ModeTest:
		return phone != "" && slices.Contains(st.TestPhones, phone)
	default:
		return false
	}
}

func (t *turn) run() error {
	now := t.b.now()
	pick := parseChoice(t.msg.Text)

	if t.c.PausedUntil != nil && now.Before(*t.c.PausedUntil) {
		// A student who asked for a person can come back with 0; a chat a
		// person answered stays theirs until the pause ends.
		if t.c.PauseReason != pauseAskedHuman || pick != 0 {
			return nil
		}
	}
	t.c.PausedUntil, t.c.PauseReason = nil, ""

	if err := t.b.out.MarkRead(t.ctx, t.msg); err != nil {
		t.b.log.Debug("mark read", "err", err)
	}

	// A chat left alone too long starts over.
	if t.c.State != stateIdle && t.c.ExpiresAt != nil && now.After(*t.c.ExpiresAt) {
		if err := t.reset(); err != nil {
			return err
		}
	}
	expires := now.Add(t.st.TTL)
	t.c.ExpiresAt = &expires

	if t.msg.Media == "audio" || t.msg.Media == "video" {
		return t.say(noVoice)
	}
	if t.c.State != stateIdle {
		switch pick {
		case 0:
			return t.showMenu(t.c.State == stateFields || t.c.State == stateReceipt)
		case 9:
			// A 9 while typing details is an answer, and in a list of nine
			// or more it picks the ninth item.
			if t.c.State != stateFields && t.listLen() < 9 {
				return t.handOff()
			}
		}
	}

	switch t.c.State {
	case stateIdle:
		if err := t.say(welcomeText(t.st)); err != nil {
			return err
		}
		return t.showMenu(false)
	case stateBrowsing:
		return t.browse(pick)
	case stateFields:
		return t.collect()
	case stateReceipt:
		return t.receipt()
	case stateDone:
		r, err := t.b.store.registration(t.ctx, t.msg.TenantID, t.c.RegistrationID)
		if err != nil {
			return err
		}
		if r.Status == "pending_review" {
			return t.say(pendingText(r.Number))
		}
		// Decided: the student already got the answer, so this is a new visit.
		if err := t.reset(); err != nil {
			return err
		}
		if err := t.say(welcomeText(t.st)); err != nil {
			return err
		}
		return t.showMenu(false)
	}
	return fmt.Errorf("unknown conversation state %q", t.c.State)
}

func (t *turn) say(text string) error {
	_, err := t.b.out.SendText(t.ctx, t.msg.DeviceID, t.msg.Chat, text)
	return err
}

// reset drops an unfinished registration and returns the chat to the start.
func (t *turn) reset() error {
	if t.c.RegistrationID != 0 && (t.c.State == stateFields || t.c.State == stateReceipt) {
		if err := t.b.store.abandon(t.ctx, t.msg.TenantID, t.c.RegistrationID); err != nil {
			return err
		}
	}
	t.c.State, t.c.Step, t.c.RegistrationID = stateIdle, "", 0
	return nil
}

func (t *turn) showMenu(cancelling bool) error {
	if err := t.reset(); err != nil {
		return err
	}
	text := menuText(t.st)
	if cancelling {
		text = cancelled + "\n\n" + text
	}
	t.c.State, t.c.Step = stateBrowsing, "menu"
	return t.say(text)
}

func (t *turn) handOff() error {
	until := t.b.now().Add(t.st.HumanPause)
	t.c.PausedUntil, t.c.PauseReason = &until, pauseAskedHuman
	if err := t.say(humanHandoff); err != nil {
		return err
	}
	t.alert(AlertAskedHuman, askedHumanAlert(t.msg.PushName, t.msg.Phone, t.b.publicURL))
	return nil
}

// alert tells the center's staff about something. A failure is logged and
// never stops the student's conversation.
func (t *turn) alert(kind, text string) {
	phones := t.st.AlertTargets()
	if t.b.alerts == nil || len(phones) == 0 {
		return
	}
	err := t.b.alerts.Alert(t.ctx, Alert{TenantID: t.msg.TenantID, DeviceID: t.msg.DeviceID, Kind: kind, Phones: phones, Text: text})
	if err != nil {
		t.b.log.Warn("queue staff alert", "tenant", t.msg.TenantID, "kind", kind, "err", err)
	}
}

// browse handles the menu, the course list, FAQ and course details. Steps:
// "menu", "faq", "courses:<id>,<id>…" and "course:<id>".
func (t *turn) browse(pick int) error {
	step, arg, _ := strings.Cut(t.c.Step, ":")
	switch step {
	case "menu":
		switch {
		case pick == 1:
			return t.listCourses()
		case pick == 2 && len(t.st.FAQ) > 0:
			return t.listFAQ()
		}
	case "faq":
		if pick >= 1 && pick <= len(t.st.FAQ) {
			f := t.st.FAQ[pick-1]
			return t.say(fmt.Sprintf("*%s*\n\n%s\n\nاكتب رقم سؤال تاني، أو 0 للقائمة.", f.Q, f.A))
		}
	case "courses":
		ids := strings.Split(arg, ",")
		if pick >= 1 && pick <= len(ids) {
			id, _ := strconv.ParseInt(ids[pick-1], 10, 64)
			return t.showCourse(id)
		}
	case "course":
		if pick == 1 {
			id, _ := strconv.ParseInt(arg, 10, 64)
			return t.startRegistration(id)
		}
	}
	return t.say(notUnderstood + "\n\n" + t.again())
}

// listLen is how many numbered items the current step offers, 0 when it
// is not a list.
func (t *turn) listLen() int {
	step, arg, _ := strings.Cut(t.c.Step, ":")
	switch {
	case t.c.State != stateBrowsing:
		return 0
	case step == "courses":
		return len(strings.Split(arg, ","))
	case step == "faq":
		return len(t.st.FAQ)
	}
	return 0
}

// again repeats what the current step asked, for a reply that did not fit.
func (t *turn) again() string {
	step, _, _ := strings.Cut(t.c.Step, ":")
	switch step {
	case "courses":
		return "اكتب رقم الدورة من القائمة، أو 0 للقائمة الرئيسية."
	case "course":
		return fmt.Sprintf("اكتب %s عشان تسجّل، أو %s للقائمة الرئيسية.", choice(1), choice(0))
	case "faq":
		return "اكتب رقم السؤال، أو 0 للقائمة."
	}
	return menuText(t.st)
}

func (t *turn) openCourses() ([]catalog.Course, string, error) {
	all, err := t.b.catalog.Courses(t.ctx, t.msg.TenantID)
	if err != nil {
		return nil, "", err
	}
	rate, err := t.b.catalog.Rate(t.ctx, t.msg.TenantID)
	if err != nil {
		return nil, "", err
	}
	open := slices.DeleteFunc(all, func(c catalog.Course) bool { return c.Status != catalog.StatusOpen })
	return open, rate.Rate, nil
}

func (t *turn) listCourses() error {
	courses, rate, err := t.openCourses()
	if err != nil {
		return err
	}
	if len(courses) == 0 {
		t.c.Step = "menu"
		return t.say(noOpenCourses + "\n\n" + menuText(t.st))
	}
	ids := make([]string, len(courses))
	for i, c := range courses {
		ids[i] = strconv.FormatInt(c.ID, 10)
	}
	t.c.Step = "courses:" + strings.Join(ids, ",")
	return t.say(courseListText(courses, rate))
}

func (t *turn) listFAQ() error {
	var b strings.Builder
	b.WriteString("الأسئلة الشائعة:\n\n")
	for i, f := range t.st.FAQ {
		fmt.Fprintf(&b, "%s %s\n", choice(i+1), f.Q)
	}
	b.WriteString("\nاكتب رقم السؤال.")
	t.c.Step = "faq"
	return t.say(b.String())
}

func (t *turn) showCourse(id int64) error {
	c, err := t.b.catalog.Course(t.ctx, t.msg.TenantID, id)
	if errors.Is(err, catalog.ErrNotFound) || (err == nil && c.Status != catalog.StatusOpen) {
		return t.listCoursesAfter(courseGone)
	}
	if err != nil {
		return err
	}
	rate, err := t.b.catalog.Rate(t.ctx, t.msg.TenantID)
	if err != nil {
		return err
	}
	t.c.Step = "course:" + strconv.FormatInt(id, 10)
	return t.say(courseText(c, rate.Rate))
}

// listCoursesAfter explains why a course went away, then lists what is open.
func (t *turn) listCoursesAfter(note string) error {
	if err := t.say(note); err != nil {
		return err
	}
	return t.listCourses()
}

func (t *turn) startRegistration(courseID int64) error {
	c, err := t.b.catalog.Course(t.ctx, t.msg.TenantID, courseID)
	if errors.Is(err, catalog.ErrNotFound) || (err == nil && c.Status != catalog.StatusOpen) {
		return t.listCoursesAfter(courseGone)
	}
	if err != nil {
		return err
	}
	rate, err := t.b.catalog.Rate(t.ctx, t.msg.TenantID)
	if err != nil {
		return err
	}
	amount, ok := amountSDG(c, rate.Rate)
	if !ok {
		return t.say(priceProblem)
	}
	fields, err := t.b.store.Fields(t.ctx, t.msg.TenantID)
	if err != nil {
		return err
	}
	r, err := t.b.store.startRegistration(t.ctx, t.msg.TenantID, c.ID, t.contact, c.Price+" "+c.Currency, amount)
	if err != nil {
		return err
	}
	t.c.State, t.c.RegistrationID = stateFields, r.ID
	if err := t.say(registrationStarted(c)); err != nil {
		return err
	}
	return t.askField(fields, 0)
}

func (t *turn) askField(fields []Field, i int) error {
	t.c.Step = fields[i].Key
	return t.say(fieldPrompt(fields[i], i, len(fields)))
}

// collect takes the answer to the field the bot last asked for.
func (t *turn) collect() error {
	fields, err := t.b.store.Fields(t.ctx, t.msg.TenantID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(fields, func(f Field) bool { return f.Key == t.c.Step })
	if i < 0 {
		// The center changed its fields mid-registration; start the list over.
		return t.askField(fields, 0)
	}
	f := fields[i]
	prompt := fieldPrompt(f, i, len(fields))

	switch f.Type {
	case "text":
		text := strings.TrimSpace(t.msg.Text)
		switch {
		case t.msg.Media != "":
			return t.say(needText + "\n" + prompt)
		case text == "":
			return t.say(prompt)
		case utf8.RuneCountInString(text) > 200:
			return t.say(tooLong)
		}
		if err := t.b.store.setAnswer(t.ctx, t.msg.TenantID, t.c.RegistrationID, f.Key, text); err != nil {
			return err
		}
	default:
		kind := files.KindMedia
		if f.Key == "id_document" {
			kind = files.KindIDDocument
		}
		saved, reply, err := t.saveAttachment(f.Type == "file", kind)
		if err != nil || reply != "" {
			if reply != "" {
				return t.say(reply + "\n" + prompt)
			}
			return err
		}
		if err := t.b.store.setAnswer(t.ctx, t.msg.TenantID, t.c.RegistrationID, f.Key, map[string]int64{"file_id": saved.ID}); err != nil {
			return err
		}
	}

	if i+1 < len(fields) {
		return t.askField(fields, i+1)
	}
	return t.askPayment()
}

func (t *turn) askPayment() error {
	r, err := t.b.store.registration(t.ctx, t.msg.TenantID, t.c.RegistrationID)
	if err != nil {
		return err
	}
	accounts, err := t.b.catalog.PaymentAccounts(t.ctx, t.msg.TenantID)
	if err != nil {
		return err
	}
	if len(accounts) == 0 {
		return t.say(noAccounts)
	}
	t.c.State, t.c.Step = stateReceipt, ""
	return t.say(paymentText(r.AmountSDG, accounts))
}

func (t *turn) receipt() error {
	saved, reply, err := t.saveAttachment(true, files.KindReceipt)
	if err != nil {
		return err
	}
	if reply != "" {
		return t.say(reply + "\nرسّل صورة إشعار التحويل أو ملف PDF.")
	}
	if saved.Duplicate {
		t.b.log.Info("receipt already seen", "tenant", t.msg.TenantID, "registration", t.c.RegistrationID)
	}
	if err := t.b.store.setRegistrationStatus(t.ctx, t.msg.TenantID, t.c.RegistrationID, "pending_review"); err != nil {
		return err
	}
	r, err := t.b.store.registration(t.ctx, t.msg.TenantID, t.c.RegistrationID)
	if err != nil {
		return err
	}
	t.c.State, t.c.Step = stateDone, ""
	if err := t.say(receivedText(r.Number)); err != nil {
		return err
	}
	c, err := t.b.catalog.Course(t.ctx, t.msg.TenantID, r.CourseID)
	if err != nil {
		return err
	}
	t.alert(AlertNewRegistration, newRegistrationAlert(r, c.Title, t.msg.PushName, t.msg.Phone, saved.Duplicate, t.b.publicURL))
	return nil
}

// saveAttachment stores the message's image, or image or PDF when pdf is
// true. A non-empty reply means the student sent the wrong thing and should
// be told so.
func (t *turn) saveAttachment(pdf bool, kind string) (files.Saved, string, error) {
	wrong := needImage
	if pdf {
		wrong = needImageOrPDF
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(t.msg.Mimetype, ";")[0]))
	switch {
	case t.msg.Media == "image":
	case t.msg.Media == "document" && pdf && (contentType == "application/pdf" || strings.HasPrefix(contentType, "image/")):
	default:
		return files.Saved{}, wrong, nil
	}
	if !files.Allowed(contentType) {
		return files.Saved{}, wrong, nil
	}
	data, err := t.b.out.DownloadMedia(t.ctx, t.msg)
	if errors.Is(err, wa.ErrTooLarge) {
		return files.Saved{}, tooLarge, nil
	}
	if err != nil {
		t.b.log.Warn("download attachment", "tenant", t.msg.TenantID, "err", err)
		return files.Saved{}, fileFailed, nil
	}
	saved, err := t.b.files.Save(t.ctx, t.msg.TenantID, t.c.RegistrationID, kind, contentType, data)
	return saved, "", err
}
