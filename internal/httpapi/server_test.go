package httpapi_test

import (
	"context"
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
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/config"
	"github.com/TajAlasfiyaa/markaz/internal/httpapi"
	"github.com/TajAlasfiyaa/markaz/internal/schedule"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

type noPairer struct{}

func (noPairer) Pair(context.Context, int64, int64) (<-chan wa.PairUpdate, error) {
	return nil, wa.ErrDeviceNotFound
}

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
