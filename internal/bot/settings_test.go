package bot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
)

func TestSettingsValidation(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	_, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{
		Mode:            ModeOn,
		FAQ:             []FAQ{{Q: "سؤال بدون جواب"}},
		HumanPauseHours: 100,
		TTLMinutes:      5,
	})
	var verr *validation.Error
	if !errors.As(err, &verr) {
		t.Fatalf("want validation error, got %v", err)
	}
	for field, want := range map[string]string{"faq": "incomplete", "human_pause_hours": "invalid", "conversation_ttl_minutes": "invalid"} {
		if verr.Fields[field] != want {
			t.Errorf("%s = %q, want %q", field, verr.Fields[field], want)
		}
	}

	nine := make([]FAQ, 9)
	for i := range nine {
		nine[i] = FAQ{Q: "س", A: "ج"}
	}
	if _, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeOn, FAQ: nine}); !errors.As(err, &verr) || verr.Fields["faq"] != "too_many" {
		t.Fatalf("nine FAQ entries: %v", err)
	}

	saved, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{
		Mode:    ModeOn,
		Welcome: " مرحب بيك في مركز النور ",
		FAQ:     []FAQ{{Q: " وين المركز؟ ", A: "الخرطوم، شارع 15"}, {}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Welcome != "مرحب بيك في مركز النور" || len(saved.FAQ) != 1 || saved.FAQ[0].Q != "وين المركز؟" ||
		saved.HumanPauseHours != 12 || saved.TTLMinutes != 120 {
		t.Fatalf("saved: %+v", saved)
	}
	expect(t, saved.Preview, "مرحب بيك في مركز النور", "2️⃣ أسئلة شائعة")

	// The bot answers from the saved FAQ.
	h.send("hi")
	expect(t, h.send("2"), "1️⃣ وين المركز؟")
	expect(t, h.send("1"), "الخرطوم، شارع 15")
}

func TestCustomFields(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.addCourse(catalog.CourseInput{Title: "بايثون", Price: "1000", Status: "open"})
	if _, err := h.bot.catalog.CreatePaymentAccount(ctx, h.tenant, catalog.PaymentAccountInput{
		Label: "بنكك", AccountName: "مركز", AccountNumber: "1",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.bot.store.SetFields(ctx, h.tenant, nil); err == nil {
		t.Fatal("empty field list accepted")
	}
	if _, err := h.bot.store.SetFields(ctx, h.tenant, []Field{{Label: "x", Type: "video"}}); err == nil {
		t.Fatal("unknown field type accepted")
	}
	fields, err := h.bot.store.SetFields(ctx, h.tenant, []Field{
		{Key: "full_name", Label: "الاسم", Type: "text"},
		{Label: "الجامعة", Type: "text"},
		{Label: "الشهادة", Type: "file"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if fields[0].Key != "full_name" || !strings.HasPrefix(fields[1].Key, "field_") || fields[1].Key == fields[2].Key {
		t.Fatalf("keys: %+v", fields)
	}

	h.send("hi")
	h.send("1")
	h.send("1")
	expect(t, h.send("1"), "(1 من 3) اكتب الاسم")
	expect(t, h.send("أحمد"), "(2 من 3) اكتب الجامعة")
	expect(t, h.send("جامعة الخرطوم"), "(3 من 3) رسّل الشهادة (صورة أو PDF)")
	expect(t, h.deliver(docMessage("application/pdf")), "المبلغ المطلوب")

	var university string
	if err := h.pool.QueryRow(ctx, `SELECT data->>$2 FROM registrations WHERE tenant_id = $1`, h.tenant, fields[1].Key).
		Scan(&university); err != nil || university != "جامعة الخرطوم" {
		t.Fatalf("university = %q, %v", university, err)
	}
}

func TestAlerts(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.addCourse(catalog.CourseInput{Title: "بايثون", Price: "25000", Status: "open"})
	if _, err := h.bot.catalog.CreatePaymentAccount(ctx, h.tenant, catalog.PaymentAccountInput{
		Label: "بنكك", AccountName: "مركز", AccountNumber: "1",
	}); err != nil {
		t.Fatal(err)
	}

	// With no alert numbers set, alerts go to the owner's signup number.
	h.send("hi")
	h.send("1")
	h.send("1")
	h.send("1")
	h.send("محمد")
	h.sendImage()
	h.sendImage()
	if len(h.alerts.sent) != 1 {
		t.Fatalf("alerts after a registration: %+v", h.alerts.sent)
	}
	a := h.alerts.sent[0]
	if a.Kind != AlertNewRegistration || len(a.Phones) != 1 || a.Phones[0] != "249912345678" || a.DeviceID != h.device {
		t.Fatalf("registration alert: %+v", a)
	}
	expect(t, a.Text, "طلب تسجيل جديد #1", "بايثون", "25,000 جنيه", "https://markaz.test/registrations")

	h.send("0")
	h.send("9")
	if len(h.alerts.sent) != 2 || h.alerts.sent[1].Kind != AlertAskedHuman {
		t.Fatalf("alerts after asking for a person: %+v", h.alerts.sent)
	}
	expect(t, h.alerts.sent[1].Text, "+"+studentPhone, "https://markaz.test/conversations")

	// A center's alert number is staff: the bot never answers it.
	if _, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeOn, AlertPhones: []string{"0911111111"}}); err != nil {
		t.Fatal(err)
	}
	h.clock = h.clock.Add(24 * time.Hour)
	if got := h.send("hi"); got != "" {
		t.Fatalf("bot answered the alert number: %q", got)
	}
	if _, err := h.bot.store.UpdateSettings(ctx, h.tenant, SettingsInput{Mode: ModeOn, AlertPhones: []string{"1", "2", "3", "4"}}); err == nil {
		t.Fatal("bad alert numbers accepted")
	}
}
