// Package httpapi serves the JSON API the web dashboard talks to.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/admin"
	"github.com/TajAlasfiyaa/markaz/internal/billing"
	"github.com/TajAlasfiyaa/markaz/internal/bot"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/config"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/registrations"
	"github.com/TajAlasfiyaa/markaz/internal/schedule"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

// Pairer links WhatsApp numbers. *wa.Manager implements it.
type Pairer interface {
	Pair(ctx context.Context, tenantID, deviceID int64) (<-chan wa.PairUpdate, error)
}

// Pinger checks the database. *pgxpool.Pool implements it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Server holds the API's dependencies.
type Server struct {
	Config        config.Config
	Accounts      *account.Store
	Admin         *admin.Store
	Billing       *billing.Store
	Schedule      *schedule.Store
	Groups        GroupLister
	Catalog       *catalog.Store
	Bot           *bot.Store
	Registrations *registrations.Store
	Files         *files.Store
	Devices       *wa.DeviceStore
	Pairer        Pairer
	DB            Pinger
	Log           *slog.Logger
}

// Handler returns the routed HTTP handler.
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, s.logRequests, middleware.Recoverer)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r.Get("/readyz", s.handleReady)

	r.Route("/api", func(r chi.Router) {
		r.Use(requireJSONBody, noStore)
		r.Post("/auth/signup", s.handleSignup)
		r.Post("/auth/login", s.handleLogin)
		r.Post("/auth/logout", s.handleLogout)

		r.With(s.requireUser).Get("/me", s.handleMe)

		r.Route("/admin", func(r chi.Router) {
			r.Use(s.requireUser, requireRole(account.RoleSuperadmin))
			r.Get("/tenants", s.handleAdminTenants)
			r.Get("/tenants/{id}", s.handleAdminTenant)
			r.Post("/tenants/{id}/status", s.handleAdminSetStatus)
			r.Post("/tenants/{id}/grant", s.handleAdminGrant)
			r.Put("/tenants/{id}/owner-phone", s.handleAdminOwnerPhone)
			r.Get("/devices", s.handleAdminDevices)
			r.Get("/plans", s.handleAdminPlans)
			r.Post("/plans", s.handleAdminSavePlan)
			r.Put("/plans/{id}", s.handleAdminSavePlan)
			r.Put("/accounts", s.handleAdminSetAccounts)
			r.Get("/payments", s.handleAdminPayments)
			r.Post("/payments/{id}/approve", s.handleAdminApprovePayment)
			r.Post("/payments/{id}/reject", s.handleAdminRejectPayment)
			r.With(cacheable).Get("/files/{id}", s.handleAdminReceipt)
		})

		// Everything below acts on the signed-in user's own center.
		r.Group(func(r chi.Router) {
			r.Use(s.requireUser, requireTenant)
			r.Get("/devices", s.handleListDevices)
			r.Post("/devices", s.handleCreateDevice)
			r.Get("/devices/{id}/pair", s.handlePairDevice)
			r.Get("/devices/{id}/groups", s.handleDeviceGroups)
			r.Post("/devices/{id}/groups/refresh", s.handleRefreshGroups)

			r.Get("/courses", s.handleListCourses)
			r.Post("/courses", s.handleCreateCourse)
			r.Get("/courses/{id}", s.handleGetCourse)
			r.Put("/courses/{id}", s.handleUpdateCourse)
			r.Delete("/courses/{id}", s.handleDeleteCourse)
			r.Get("/courses/{id}/schedule", s.handleCourseSchedule)
			r.Put("/courses/{id}/schedule/target", s.handleScheduleTarget)
			r.Post("/courses/{id}/schedule/messages", s.handleAddScheduled)
			r.Post("/courses/{id}/schedule/default", s.handleDefaultSeries)
			r.Put("/schedule/messages/{id}", s.handleUpdateScheduled)
			r.Delete("/schedule/messages/{id}", s.handleDeleteScheduled)
			r.Post("/schedule/messages/{id}/resend", s.handleResendScheduled)
			r.Get("/schedule/upcoming", s.handleScheduleUpcoming)

			r.Get("/registrations", s.handleListRegistrations)
			r.Get("/registrations/{id}", s.handleGetRegistration)
			r.Post("/registrations/{id}/approve", s.handleApproveRegistration)
			r.Post("/registrations/{id}/reject", s.handleRejectRegistration)
			r.With(cacheable).Get("/files/{id}", s.handleFile)

			r.Get("/conversations", s.handlePausedChats)
			r.Post("/conversations/{id}/resume", s.handleResumeChat)

			r.Get("/bot", s.handleBotSettings)
			r.Put("/bot", s.handleUpdateBotSettings)
			r.Get("/bot/fields", s.handleBotFields)
			r.Put("/bot/fields", s.handleSetBotFields)

			r.Get("/subscription", s.handleSubscription)
			r.Post("/subscription/payments", s.handleSubmitPayment)

			r.Get("/payment", s.handlePaymentSettings)
			r.Put("/payment/rate", s.handleSetRate)
			r.Post("/payment/accounts", s.handleCreatePaymentAccount)
			r.Put("/payment/accounts/order", s.handleReorderPaymentAccounts)
			r.Put("/payment/accounts/{id}", s.handleUpdatePaymentAccount)
			r.Delete("/payment/accounts/{id}", s.handleDeletePaymentAccount)
		})
		r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
		})
	})

	if s.Config.WebDir != "" {
		if info, err := os.Stat(s.Config.WebDir); err == nil && info.IsDir() {
			r.NotFound(spaHandler(s.Config.WebDir))
		}
	}
	return r
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.DB.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database not reachable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		if r.URL.Path == "/healthz" {
			return
		}
		s.Log.Info("http", "method", r.Method, "path", r.URL.Path, "status", ww.Status(),
			"ms", time.Since(start).Milliseconds(), "req", middleware.GetReqID(r.Context()))
	})
}

// requireJSONBody rejects writes that are not JSON. Browsers cannot send a
// cross-site JSON request without a CORS preflight, so together with
// SameSite cookies this blocks CSRF.
func requireJSONBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "json_required", "send application/json")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// cacheable lifts noStore for a route that sets its own Cache-Control.
func cacheable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Del("Cache-Control")
		next.ServeHTTP(w, r)
	})
}

// spaHandler serves the built web UI, falling back to index.html so
// client-side routes work on reload.
func spaHandler(dir string) http.HandlerFunc {
	files := http.FileServer(http.Dir(dir))
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		clean := filepath.Clean("/" + r.URL.Path)
		if info, err := os.Stat(filepath.Join(dir, clean)); err == nil && !info.IsDir() {
			if strings.HasPrefix(clean, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	}
}

type apiError struct {
	Error   string            `json:"error"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiError{Error: code, Message: msg})
}

// readJSON decodes a small JSON body into v, rejecting unknown fields.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONLimit(w, r, v, 1<<20)
}

// readJSONLimit is readJSON for a body of up to limit bytes.
func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", err.Error())
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "bad_json", "body must hold a single JSON object")
		return false
	}
	return true
}
