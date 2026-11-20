package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TajAlasfiyaa/markaz/internal/admin"
	"github.com/TajAlasfiyaa/markaz/internal/billing"
	"github.com/TajAlasfiyaa/markaz/internal/bot"
	"github.com/TajAlasfiyaa/markaz/internal/catalog"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/platform/validation"
	"github.com/TajAlasfiyaa/markaz/internal/registrations"
	"github.com/TajAlasfiyaa/markaz/internal/schedule"
)

func (s *Server) handleListCourses(w http.ResponseWriter, r *http.Request) {
	courses, err := s.Catalog.Courses(r.Context(), userFrom(r.Context()).TenantID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"courses": courses})
}

func (s *Server) handleGetCourse(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := s.Catalog.Course(r.Context(), userFrom(r.Context()).TenantID, id)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	var in catalog.CourseInput
	if !readJSON(w, r, &in) {
		return
	}
	c, err := s.Catalog.CreateCourse(r.Context(), userFrom(r.Context()).TenantID, in)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateCourse(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in catalog.CourseInput
	if !readJSON(w, r, &in) {
		return
	}
	tenantID := userFrom(r.Context()).TenantID
	c, err := s.Catalog.UpdateCourse(r.Context(), tenantID, id, in)
	if s.storeError(w, r, err) {
		return
	}
	// Moving the start date moves the course's scheduled messages with it.
	if err := s.Schedule.Reschedule(r.Context(), tenantID, id); err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteCourse(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.Catalog.DeleteCourse(r.Context(), userFrom(r.Context()).TenantID, id)
	if s.storeError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePaymentSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := userFrom(r.Context()).TenantID
	accounts, err := s.Catalog.PaymentAccounts(r.Context(), tenantID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	rate, err := s.Catalog.Rate(r.Context(), tenantID)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accounts, "usd_rate": rate.Rate, "usd_rate_updated_at": rate.UpdatedAt})
}

func (s *Server) handleSetRate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rate string `json:"usd_rate"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	rate, err := s.Catalog.SetRate(r.Context(), userFrom(r.Context()).TenantID, body.Rate)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"usd_rate": rate.Rate, "usd_rate_updated_at": rate.UpdatedAt})
}

func (s *Server) handleCreatePaymentAccount(w http.ResponseWriter, r *http.Request) {
	var in catalog.PaymentAccountInput
	if !readJSON(w, r, &in) {
		return
	}
	a, err := s.Catalog.CreatePaymentAccount(r.Context(), userFrom(r.Context()).TenantID, in)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleUpdatePaymentAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in catalog.PaymentAccountInput
	if !readJSON(w, r, &in) {
		return
	}
	a, err := s.Catalog.UpdatePaymentAccount(r.Context(), userFrom(r.Context()).TenantID, id, in)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeletePaymentAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.Catalog.DeletePaymentAccount(r.Context(), userFrom(r.Context()).TenantID, id)
	if s.storeError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReorderPaymentAccounts(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	err := s.Catalog.ReorderPaymentAccounts(r.Context(), userFrom(r.Context()).TenantID, body.IDs)
	if s.storeError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pathID reads the {id} URL parameter, answering 404 when it is not a number.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "not found")
		return 0, false
	}
	return id, true
}

// storeError writes the response for a store error and reports whether
// there was one.
func (s *Server) storeError(w http.ResponseWriter, r *http.Request, err error) bool {
	var verr *validation.Error
	switch {
	case err == nil:
		return false
	case errors.As(err, &verr):
		writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: "invalid", Message: "check the highlighted fields", Fields: verr.Fields})
	case errors.Is(err, catalog.ErrNotFound), errors.Is(err, registrations.ErrNotFound), errors.Is(err, files.ErrNotFound), errors.Is(err, bot.ErrNotFound), errors.Is(err, admin.ErrNotFound),
		errors.Is(err, admin.ErrPlanNotFound), errors.Is(err, admin.ErrPaymentNotFound), errors.Is(err, schedule.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, registrations.ErrNotPending), errors.Is(err, admin.ErrNotPending):
		writeError(w, http.StatusConflict, "not_pending", "already decided")
	case errors.Is(err, schedule.ErrNoTarget):
		writeError(w, http.StatusConflict, "no_target", "pick the course group and start date first")
	case errors.Is(err, billing.ErrPending):
		writeError(w, http.StatusConflict, "pending_exists", "a payment is already waiting for review")
	case errors.Is(err, catalog.ErrInUse):
		writeError(w, http.StatusConflict, "in_use", "the course has registrations; close it instead")
	default:
		s.internalError(w, r, err)
	}
	return true
}
