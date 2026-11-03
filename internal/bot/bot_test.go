package bot

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

// fakeMessenger records what the bot sends.
type fakeMessenger struct {
	sent []string
}

func (f *fakeMessenger) SendText(_ context.Context, _ int64, _, text string) (string, error) {
	f.sent = append(f.sent, text)
	return "id", nil
}

func (f *fakeMessenger) DownloadMedia(context.Context, wa.Inbound) ([]byte, error) {
	return []byte("fake image bytes"), nil
}

func (f *fakeMessenger) MarkRead(context.Context, wa.Inbound) error { return nil }

// last returns the messages sent since the previous call.
func (f *fakeMessenger) last() string {
	out := strings.Join(f.sent, "\n---\n")
	f.sent = nil
	return out
}

type fakeAlerter struct{ sent []Alert }

func (f *fakeAlerter) Alert(_ context.Context, a Alert) error {
	f.sent = append(f.sent, a)
	return nil
}

type harness struct {
	t      *testing.T
	pool   *pgxpool.Pool
	bot    *Bot
	out    *fakeMessenger
	alerts *fakeAlerter
	tenant int64
	device int64
	clock  time.Time
}

const studentPhone = "249911111111"

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	u, err := account.NewStore(pool).Signup(ctx, account.SignupInput{
		CenterName: "مركز النور", OwnerPhone: "0912345678", Email: "nour@example.com", Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	d, err := wa.NewDeviceStore(pool).Create(ctx, u.TenantID, wa.RoleRegistration)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, pool: pool, out: &fakeMessenger{}, tenant: u.TenantID, device: d.ID,
		clock: time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)}
	h.bot = New(NewStore(pool), catalog.NewStore(pool), files.NewStore(pool, t.TempDir()), "https://markaz.test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.alerts = &fakeAlerter{}
	h.bot.SetAlerter(h.alerts)
	h.bot.SetMessenger(h.out)
	h.bot.now = func() time.Time { return h.clock }
	if _, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeOn}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO entitlements (tenant_id, module, starts_at, expires_at)
		VALUES ($1, 'auto_reply', now() - interval '1 day', now() + interval '30 days')`, h.tenant); err != nil {
		t.Fatal(err)
	}
	return h
}

// send delivers a message from the student and returns the bot's replies.
func (h *harness) send(text string) string {
	h.t.Helper()
	return h.deliver(wa.Inbound{Text: text})
}

func (h *harness) sendImage() string {
	h.t.Helper()
	return h.deliver(wa.Inbound{Media: "image", Mimetype: "image/jpeg"})
}

func (h *harness) deliver(msg wa.Inbound) string {
	h.t.Helper()
	msg.TenantID, msg.DeviceID, msg.DeviceRole = h.tenant, h.device, wa.RoleRegistration
	msg.Chat, msg.Sender, msg.Phone = studentPhone+"@s.whatsapp.net", studentPhone+"@s.whatsapp.net", studentPhone
	msg.MessageID = "m" + h.clock.Format("150405.000")
	h.clock = h.clock.Add(time.Second)
	h.bot.handle(msg)
	return h.out.last()
}

func expect(t *testing.T, reply string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(reply, w) {
			t.Fatalf("reply lacks %q:\n%s", w, reply)
		}
	}
}

func (h *harness) addCourse(in catalog.CourseInput) catalog.Course {
	h.t.Helper()
	c, err := h.bot.catalog.CreateCourse(context.Background(), h.tenant, in)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

func TestRegistrationFlow(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.bot.catalog.SetRate(ctx, h.tenant, "2700"); err != nil {
		t.Fatal(err)
	}
	h.addCourse(catalog.CourseInput{Title: "مسودة", Price: "1"})
	h.addCourse(catalog.CourseInput{Title: "دورة الإنجليزي", Price: "50", Currency: "USD", Status: "open",
		StartsOn: "2026-12-01", Description: "8 أسابيع"})
	if _, err := h.bot.catalog.CreatePaymentAccount(ctx, h.tenant, catalog.PaymentAccountInput{
		Label: "بنكك", AccountName: "مركز النور", AccountNumber: "7654321",
	}); err != nil {
		t.Fatal(err)
	}

	expect(t, h.send("السلام عليكم"), "أهلاً بيك في مركز النور", "الدورات المتاحة")
	expect(t, h.send("5"), "ما فهمت")

	list := h.send("١") // Arabic-Indic digit
	expect(t, list, "دورة الإنجليزي (135,000 جنيه)")
	if strings.Contains(list, "مسودة") {
		t.Fatalf("draft course listed:\n%s", list)
	}
	expect(t, h.send("1️⃣"), "8 أسابيع", "135,000 جنيه", "1 ديسمبر 2026")
	expect(t, h.send("1"), "بنبدأ تسجيلك", "(1 من 2) اكتب الاسم الكامل")

	// The price is fixed when registration starts.
	if _, err := h.bot.catalog.SetRate(ctx, h.tenant, "3000"); err != nil {
		t.Fatal(err)
	}

	expect(t, h.sendImage(), "محتاجين نص")
	expect(t, h.send("محمد أحمد علي"), "(2 من 2) رسّل صورة إثبات الشخصية")
	expect(t, h.send("ما عندي هسع"), "محتاجين صورة")
	expect(t, h.sendImage(), "135,000 جنيه", "بنكك", "7654321")
	expect(t, h.send("حولت"), "صورة إشعار التحويل")
	expect(t, h.sendImage(), "تم استلام طلبك رقم #1")
	expect(t, h.send("في رد؟"), "طلبك رقم #1 قيد المراجعة")

	var status, amount, name string
	var fileCount int
	err := h.pool.QueryRow(ctx, `SELECT status, trim_scale(amount_sdg)::text, data->>'full_name',
		(SELECT count(*) FROM files f WHERE f.registration_id = r.id)
		FROM registrations r WHERE tenant_id = $1`, h.tenant).Scan(&status, &amount, &name, &fileCount)
	if err != nil {
		t.Fatal(err)
	}
	if status != "pending_review" || amount != "135000" || name != "محمد أحمد علي" || fileCount != 2 {
		t.Fatalf("registration: status=%s amount=%s name=%s files=%d", status, amount, name, fileCount)
	}

	// Once decided, the next message is a fresh visit.
	if _, err := h.pool.Exec(ctx, `UPDATE registrations SET status = 'approved' WHERE tenant_id = $1`, h.tenant); err != nil {
		t.Fatal(err)
	}
	expect(t, h.send("شكراً"), "أهلاً بيك", "اختار رقم من القائمة")
}

func TestCancelAndExpiry(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.addCourse(catalog.CourseInput{Title: "بايثون", Price: "25000", Status: "open"})

	h.send("hi")
	h.send("1")
	h.send("1")
	expect(t, h.send("1"), "الاسم الكامل")
	expect(t, h.send("0"), "اتلغى التسجيل", "اختار رقم")

	h.send("1")
	h.send("1")
	h.send("1")
	// Two hours of silence: the registration is abandoned and the chat starts over.
	h.clock = h.clock.Add(3 * time.Hour)
	expect(t, h.send("سلام"), "أهلاً بيك")

	var abandoned int
	if err := h.pool.QueryRow(ctx, `SELECT count(*) FROM registrations WHERE tenant_id = $1 AND status = 'abandoned'`,
		h.tenant).Scan(&abandoned); err != nil {
		t.Fatal(err)
	}
	if abandoned != 2 {
		t.Fatalf("abandoned registrations = %d, want 2", abandoned)
	}
}

func TestHumanHandoff(t *testing.T) {
	h := newHarness(t)
	h.send("hi")
	expect(t, h.send("9"), "حوّلتك لموظف")
	if got := h.send("وين الموظف؟"); got != "" {
		t.Fatalf("bot answered while paused: %q", got)
	}
	expect(t, h.send("0"), "اختار رقم")

	// A staff reply from the phone silences the bot, and 0 does not undo it.
	if err := h.bot.pauseForStaff(context.Background(), h.tenant, h.device, studentPhone+"@s.whatsapp.net"); err != nil {
		t.Fatal(err)
	}
	if got := h.send("0"); got != "" {
		t.Fatalf("bot answered after staff reply: %q", got)
	}

	// The dashboard lists the chat, and resuming it brings the bot back.
	ctx := context.Background()
	paused, err := h.bot.store.PausedChats(ctx, h.tenant, h.clock)
	if err != nil || len(paused) != 1 || paused[0].Reason != pauseStaffReplied || paused[0].Phone != studentPhone {
		t.Fatalf("paused chats: %+v %v", paused, err)
	}
	if err := h.bot.store.Resume(ctx, h.tenant+1, paused[0].ID); err == nil {
		t.Fatal("another tenant resumed the chat")
	}
	if err := h.bot.store.Resume(ctx, h.tenant, paused[0].ID); err != nil {
		t.Fatal(err)
	}
	if paused, _ := h.bot.store.PausedChats(ctx, h.tenant, h.clock); len(paused) != 0 {
		t.Fatalf("still paused after resume: %+v", paused)
	}
	expect(t, h.send("سلام"), "اختار رقم")
}

func TestModes(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeOff}); err != nil {
		t.Fatal(err)
	}
	if got := h.send("hi"); got != "" {
		t.Fatalf("bot answered while off: %q", got)
	}
	if _, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeTest}); err == nil {
		t.Fatal("test mode without phones accepted")
	}
	if _, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeTest, TestPhones: []string{"0922 222 222"}}); err != nil {
		t.Fatal(err)
	}
	if got := h.send("hi"); got != "" {
		t.Fatalf("bot answered a number not on the test list: %q", got)
	}
	in, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeTest, TestPhones: []string{"0911111111"}})
	if err != nil || in.TestPhones[0] != studentPhone {
		t.Fatalf("normalized phones: %v %v", in.TestPhones, err)
	}
	expect(t, h.send("hi"), "أهلاً بيك")
}

func TestParseChoiceAndAmounts(t *testing.T) {
	for in, want := range map[string]int{"1": 1, " 2 ": 2, "٣": 3, "4️⃣": 4, "1.": 1, "سلام": -1, "": -1, "1 2 3 4": -1} {
		if got := parseChoice(in); got != want {
			t.Errorf("parseChoice(%q) = %d, want %d", in, got, want)
		}
	}
	if got, _ := amountSDG(catalog.Course{Price: "49.5", Currency: "USD"}, "2700.25"); got != "133662" {
		t.Errorf("amountSDG = %s, want 133662", got)
	}
	if got := formatAmount("1234567"); got != "1,234,567" {
		t.Errorf("formatAmount = %s", got)
	}
}

func TestNinthCourse(t *testing.T) {
	h := newHarness(t)
	for i := 1; i <= 9; i++ {
		h.addCourse(catalog.CourseInput{Title: fmt.Sprintf("دورة %d", i), Price: "1000", Status: "open"})
	}
	h.send("hi")
	expect(t, h.send("1"), "9️⃣ دورة")
	if got := h.send("9"); strings.Contains(got, "حوّلتك") || !strings.Contains(got, "سجّل في الدورة") {
		t.Fatalf("9 in a long list did not pick the ninth course:\n%s", got)
	}
	expect(t, h.send("9"), "حوّلتك لموظف") // outside the list, 9 still means a person
}

func docMessage(mimetype string) wa.Inbound {
	return wa.Inbound{Media: "document", Mimetype: mimetype}
}

func TestNeedsSubscription(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.pool.Exec(ctx, `UPDATE entitlements SET expires_at = now() - interval '1 hour', starts_at = now() - interval '2 days'
		WHERE tenant_id = $1`, h.tenant); err != nil {
		t.Fatal(err)
	}
	if got := h.send("hi"); got != "" {
		t.Fatalf("bot answered after the subscription ended: %q", got)
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO entitlements (tenant_id, module, starts_at, expires_at)
		VALUES ($1, 'auto_reply', now() - interval '1 minute', now() + interval '1 day')`, h.tenant); err != nil {
		t.Fatal(err)
	}
	expect(t, h.send("hi"), "أهلاً بيك")
	if _, err := h.pool.Exec(ctx, `UPDATE tenants SET status = 'suspended' WHERE id = $1`, h.tenant); err != nil {
		t.Fatal(err)
	}
	if got := h.send("hi"); got != "" {
		t.Fatalf("bot answered for a suspended center: %q", got)
	}
}
