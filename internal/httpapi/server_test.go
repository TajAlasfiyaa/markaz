package httpapi_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/admin"
	"github.com/TajAlasfiyaa/markaz/internal/billing"
	"github.com/TajAlasfiyaa/markaz/internal/bot"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/config"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/httpapi"
	"github.com/TajAlasfiyaa/markaz/internal/registrations"
	"github.com/TajAlasfiyaa/markaz/internal/schedule"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

type noPairer struct{}

func (noPairer) Pair(context.Context, int64, int64) (<-chan wa.PairUpdate, error) {
	return nil, wa.ErrDeviceNotFound
}

type fakeGroups struct{ groups []wa.Group }

func (f fakeGroups) Groups(context.Context, int64) ([]wa.Group, error) { return f.groups, nil }

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (c *client) do(method, path, body string) (int, map[string]any) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func TestAuthAndDevices(t *testing.T) {
	pool := testdb.New(t)
	api := &httpapi.Server{
		Config:   config.Config{Env: "dev", SessionTTL: time.Hour},
		Accounts: account.NewStore(pool),
		Admin:    admin.NewStore(pool),
		Catalog:  catalog.NewStore(pool),
		Schedule: schedule.NewStore(pool),
		Devices:  wa.NewDeviceStore(pool),
		Pairer:   noPairer{},
		DB:       pool,
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	srv := httptest.NewServer(api.Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}

	if code, _ := c.do("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Fatalf("me before login: %d", code)
	}

	code, body := c.do("POST", "/api/auth/signup", `{"center_name":"","owner_phone":"1","email":"x","password":"1"}`)
	if code != http.StatusUnprocessableEntity || body["fields"] == nil {
		t.Fatalf("invalid signup: %d %v", code, body)
	}

	code, body = c.do("POST", "/api/auth/signup",
		`{"center_name":"مركز النور","owner_phone":"0912345678","email":"nour@example.com","password":"a-long-password"}`)
	if code != http.StatusCreated || body["tenant_status"] != "active" {
		t.Fatalf("signup: %d %v", code, body)
	}

	code, body = c.do("GET", "/api/me", "")
	if code != http.StatusOK || body["tenant_name"] != "مركز النور" {
		t.Fatalf("me: %d %v", code, body)
	}

	if code, _ := c.do("POST", "/api/devices", `{"role":"spam"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("bad role: %d", code)
	}
	code, body = c.do("POST", "/api/devices", `{"role":"registration"}`)
	if code != http.StatusCreated || body["status"] != "new" {
		t.Fatalf("create device: %d %v", code, body)
	}
	code, body = c.do("GET", "/api/devices", "")
	if devices, _ := body["devices"].([]any); code != http.StatusOK || len(devices) != 1 {
		t.Fatalf("list devices: %d %v", code, body)
	}
	if code, _ := c.do("GET", "/api/devices/999/pair", ""); code != http.StatusNotFound {
		t.Fatalf("pair unknown device: %d", code)
	}

	code, body = c.do("POST", "/api/courses", `{"title":"","price":"x"}`)
	if fields, _ := body["fields"].(map[string]any); code != http.StatusUnprocessableEntity || fields["title"] != "required" {
		t.Fatalf("invalid course: %d %v", code, body)
	}
	code, body = c.do("POST", "/api/courses", `{"title":"دورة","price":"100","starts_on":"2026-12-01"}`)
	if code != http.StatusCreated || body["starts_on"] != "2026-12-01" {
		t.Fatalf("create course: %d %v", code, body)
	}
	courseID := fmt.Sprint(body["id"])
	code, body = c.do("PUT", "/api/courses/"+courseID, `{"title":"دورة","price":"100","status":"open"}`)
	if code != http.StatusOK || body["status"] != "open" {
		t.Fatalf("open course: %d %v", code, body)
	}
	if code, _ := c.do("DELETE", "/api/courses/"+courseID, "{}"); code != http.StatusNoContent {
		t.Fatalf("delete course: %d", code)
	}
	if code, _ := c.do("GET", "/api/courses/"+courseID, ""); code != http.StatusNotFound {
		t.Fatalf("deleted course: %d", code)
	}
	if code, body := c.do("GET", "/api/schedule/upcoming", ""); code != http.StatusOK || body["upcoming"] != float64(0) {
		t.Fatalf("upcoming schedule: %d %v", code, body)
	}

	code, body = c.do("POST", "/api/payment/accounts", `{"label":"بنكك","account_name":"مركز النور","account_number":"123"}`)
	if code != http.StatusCreated {
		t.Fatalf("create account: %d %v", code, body)
	}
	if code, body := c.do("PUT", "/api/payment/rate", `{"usd_rate":"2600"}`); code != http.StatusOK || body["usd_rate"] != "2600" {
		t.Fatalf("set rate: %d %v", code, body)
	}
	code, body = c.do("GET", "/api/payment", "")
	if accounts, _ := body["accounts"].([]any); code != http.StatusOK || len(accounts) != 1 || body["usd_rate"] != "2600" {
		t.Fatalf("payment settings: %d %v", code, body)
	}

	// A center owner cannot reach the admin pages.
	if code, _ := c.do("GET", "/api/admin/tenants", ""); code != http.StatusForbidden {
		t.Fatalf("owner on admin route: %d", code)
	}

	if code, _ := c.do("POST", "/api/auth/logout", "{}"); code != http.StatusNoContent {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := c.do("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Fatalf("me after logout: %d", code)
	}

	code, _ = c.do("POST", "/api/auth/login", `{"email":"nour@example.com","password":"wrong-password"}`)
	if code != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", code)
	}
	if code, _ := c.do("POST", "/api/auth/login", `{"email":"NOUR@example.com","password":"a-long-password"}`); code != http.StatusOK {
		t.Fatalf("login: %d", code)
	}

	// A platform admin reaches the admin pages and none of a center's.
	if _, err := api.Accounts.CreateAdmin(context.Background(), "root@example.com", "a-very-long-password"); err != nil {
		t.Fatal(err)
	}
	if code, _ := c.do("POST", "/api/auth/login", `{"email":"root@example.com","password":"a-very-long-password"}`); code != http.StatusOK {
		t.Fatalf("admin login: %d", code)
	}
	code, body = c.do("GET", "/api/admin/tenants", "")
	if tenants, _ := body["tenants"].([]any); code != http.StatusOK || len(tenants) != 1 {
		t.Fatalf("admin tenants: %d %v", code, body)
	}
	if code, _ := c.do("GET", "/api/devices", ""); code != http.StatusForbidden {
		t.Fatalf("admin on a center route: %d", code)
	}
}

func TestWritesRequireJSON(t *testing.T) {
	api := &httpapi.Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	srv := httptest.NewServer(api.Handler())
	defer srv.Close()

	res, err := http.Post(srv.URL+"/api/auth/login", "application/x-www-form-urlencoded", strings.NewReader("email=a"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("form post: %d", res.StatusCode)
	}
}

func newTestClient(t *testing.T, base string) *client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

func TestTenantIsolationAndFlows(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	fileStore := files.NewStore(pool, t.TempDir())
	botStore := bot.NewStore(pool)
	groupJID := "120363000000000001@g.us"
	api := &httpapi.Server{
		Config:        config.Config{Env: "dev", SessionTTL: time.Hour},
		Accounts:      account.NewStore(pool),
		Admin:         admin.NewStore(pool),
		Billing:       billing.NewStore(pool, fileStore),
		Schedule:      schedule.NewStore(pool),
		Groups:        fakeGroups{groups: []wa.Group{{JID: groupJID, Name: "قروب بايثون", IsAdmin: true, CheckedAt: time.Now()}}},
		Catalog:       catalog.NewStore(pool),
		Bot:           botStore,
		Registrations: registrations.NewStore(pool, botStore),
		Files:         fileStore,
		Devices:       wa.NewDeviceStore(pool),
		Pairer:        noPairer{},
		DB:            pool,
		Log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	srv := httptest.NewServer(api.Handler())
	defer srv.Close()

	// Admin sets up a plan and payment account.
	if _, err := api.Accounts.CreateAdmin(ctx, "root@example.com", "a-very-long-password"); err != nil {
		t.Fatal(err)
	}
	adm := newTestClient(t, srv.URL)
	if code, _ := adm.do("POST", "/api/auth/login", `{"email":"root@example.com","password":"a-very-long-password"}`); code != http.StatusOK {
		t.Fatalf("admin login: %d", code)
	}
	code, planBody := adm.do("POST", "/api/admin/plans", `{"module":"auto_reply","name":"الباقة الأساسية","price_sdg":"50000","period_days":30,"active":true}`)
	if code != http.StatusOK {
		t.Fatalf("create plan: %d %v", code, planBody)
	}
	planID := fmt.Sprint(planBody["id"])
	if code, body := adm.do("PUT", "/api/admin/accounts", `{"accounts":[{"label":"بنكك","account_name":"مركز","account_number":"100200"}]}`); code != http.StatusOK {
		t.Fatalf("set platform accounts: %d %v", code, body)
	}

	// Tenant A signs up and configures device, groups, course, schedule, bot, and subscription payment.
	a := newTestClient(t, srv.URL)
	if code, body := a.do("POST", "/api/auth/signup",
		`{"center_name":"مركز أ","owner_phone":"0912345678","email":"a@example.com","password":"a-long-password"}`); code != http.StatusCreated {
		t.Fatalf("signup A: %d %v", code, body)
	}
	var tenantAID int64
	if err := pool.QueryRow(ctx, `SELECT tenant_id FROM users WHERE email = 'a@example.com'`).Scan(&tenantAID); err != nil {
		t.Fatal(err)
	}
	code, devBody := a.do("POST", "/api/devices", `{"role":"registration"}`)
	if code != http.StatusCreated {
		t.Fatalf("create device A: %d %v", code, devBody)
	}
	devID := fmt.Sprint(devBody["id"])
	if code, body := a.do("POST", "/api/devices/"+devID+"/groups/refresh", `{}`); code != http.StatusOK {
		t.Fatalf("refresh groups: %d %v", code, body)
	}
	if code, body := a.do("PUT", "/api/payment/rate", `{"usd_rate":"2600"}`); code != http.StatusOK {
		t.Fatalf("set usd rate A: %d %v", code, body)
	}
	code, courseBody := a.do("POST", "/api/courses", `{"title":"بايثون","price":"100","currency":"USD","starts_on":"2026-12-15","status":"open"}`)
	if code != http.StatusCreated {
		t.Fatalf("create course A: %d %v", code, courseBody)
	}
	courseID := fmt.Sprint(courseBody["id"])
	if code, body := a.do("PUT", "/api/courses/"+courseID+"/schedule/target",
		fmt.Sprintf(`{"device_id":%s,"group_jid":%q}`, devID, groupJID)); code != http.StatusOK {
		t.Fatalf("set schedule target: %d %v", code, body)
	}
	code, schedBody := a.do("POST", "/api/courses/"+courseID+"/schedule/default", `{}`)
	if msgs, _ := schedBody["messages"].([]any); code != http.StatusOK || len(msgs) != 4 {
		t.Fatalf("default schedule: %d %v", code, schedBody)
	}
	code, schedBody = a.do("POST", "/api/courses/"+courseID+"/schedule/messages",
		`{"offset_days":2,"time_of_day":"14:00","body":"رسالة إضافية","group_action":"none"}`)
	if msgs, _ := schedBody["messages"].([]any); code != http.StatusOK || len(msgs) != 5 {
		t.Fatalf("add scheduled message: %d %v", code, schedBody)
	}
	firstMsgID := fmt.Sprint(schedBody["messages"].([]any)[0].(map[string]any)["id"])
	if code, body := a.do("GET", "/api/schedule/upcoming", ""); code != http.StatusOK || body["upcoming"] != float64(5) {
		t.Fatalf("upcoming count: %d %v", code, body)
	}

	// Bot settings & custom fields.
	if code, body := a.do("PUT", "/api/bot/fields", `{"fields":[{"key":"full_name","label":"الاسم","type":"text"},{"key":"id_doc","label":"الإثبات","type":"image"}]}`); code != http.StatusOK {
		t.Fatalf("set bot fields: %d %v", code, body)
	}
	if code, body := a.do("GET", "/api/bot", ""); code != http.StatusOK || body["mode"] != "off" {
		t.Fatalf("get bot settings: %d %v", code, body)
	}

	// Subscription receipt upload & duplicate pending lock.
	receiptB64 := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nfake-receipt"))
	payPayload := fmt.Sprintf(`{"plan_id":%s,"months":2,"receipt":{"content_type":"image/png","data":%q}}`, planID, receiptB64)
	code, payBody := a.do("POST", "/api/subscription/payments", payPayload)
	if code != http.StatusCreated {
		t.Fatalf("submit payment: %d %v", code, payBody)
	}
	payID := fmt.Sprint(payBody["id"])
	if code, _ := a.do("POST", "/api/subscription/payments", payPayload); code != http.StatusConflict {
		t.Fatalf("duplicate pending payment: %d", code)
	}

	// Fetch subscription receipt file ID and create a private student ID file for Tenant A.
	var subFileID int64
	if err := pool.QueryRow(ctx, `SELECT receipt_file_id FROM subscription_payments WHERE id = $1`, payID).Scan(&subFileID); err != nil {
		t.Fatal(err)
	}
	studentFile, err := fileStore.Save(ctx, tenantAID, 0, files.KindIDDocument, "image/png", []byte("student-id-secret"))
	if err != nil {
		t.Fatal(err)
	}

	// Admin can read subscription receipt, cannot read student ID doc, and can approve payment.
	if code, _ := adm.do("GET", fmt.Sprintf("/api/admin/files/%d", subFileID), ""); code != http.StatusOK {
		t.Fatalf("admin read subscription receipt: %d", code)
	}
	if code, _ := adm.do("GET", fmt.Sprintf("/api/admin/files/%d", studentFile.ID), ""); code != http.StatusNotFound {
		t.Fatalf("admin read student ID doc: got %d, want 404", code)
	}
	if code, _ := adm.do("POST", "/api/admin/payments/"+payID+"/approve", `{}`); code != http.StatusNoContent {
		t.Fatalf("admin approve payment: %d", code)
	}

	// Tenant A reads its own student file.
	if code, _ := a.do("GET", fmt.Sprintf("/api/files/%d", studentFile.ID), ""); code != http.StatusOK {
		t.Fatalf("tenant A read own file: %d", code)
	}

	// Tenant B must be completely isolated from every Tenant A resource.
	b := newTestClient(t, srv.URL)
	if code, body := b.do("POST", "/api/auth/signup",
		`{"center_name":"مركز ب","owner_phone":"0912345679","email":"b@example.com","password":"a-long-password"}`); code != http.StatusCreated {
		t.Fatalf("signup B: %d %v", code, body)
	}
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/api/courses/" + courseID, "", http.StatusNotFound},
		{"PUT", "/api/courses/" + courseID, `{"title":"hack","price":"1"}`, http.StatusNotFound},
		{"DELETE", "/api/courses/" + courseID, `{}`, http.StatusNotFound},
		{"GET", "/api/courses/" + courseID + "/schedule", "", http.StatusNotFound},
		{"PUT", "/api/schedule/messages/" + firstMsgID, `{"offset_days":0,"time_of_day":"10:00","body":"hack"}`, http.StatusNotFound},
		{"DELETE", "/api/schedule/messages/" + firstMsgID, `{}`, http.StatusNotFound},
		{"POST", "/api/schedule/messages/" + firstMsgID + "/resend", `{}`, http.StatusNotFound},
		{"GET", "/api/devices/" + devID + "/groups", "", http.StatusNotFound},
		{"GET", fmt.Sprintf("/api/files/%d", studentFile.ID), "", http.StatusNotFound},
		{"GET", fmt.Sprintf("/api/admin/files/%d", subFileID), "", http.StatusForbidden},
	} {
		if code, body := b.do(tc.method, tc.path, tc.body); code != tc.want {
			t.Errorf("tenant B %s %s: got %d (%v), want %d", tc.method, tc.path, code, body, tc.want)
		}
	}

	// Unauthenticated user cannot access protected files.
	anon := newTestClient(t, srv.URL)
	if code, _ := anon.do("GET", fmt.Sprintf("/api/files/%d", studentFile.ID), ""); code != http.StatusUnauthorized {
		t.Fatalf("anon file access: %d", code)
	}
	if code, _ := anon.do("GET", fmt.Sprintf("/api/admin/files/%d", subFileID), ""); code != http.StatusUnauthorized {
		t.Fatalf("anon admin file access: %d", code)
	}
}
