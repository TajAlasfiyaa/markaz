package httpapi

import (
	"net/http"
	"os"
	"strconv"

	"github.com/TajAlasfiyaa/markaz/internal/registrations"
)

func (s *Server) handleListRegistrations(w http.ResponseWriter, r *http.Request) {
	tenantID := userFrom(r.Context()).TenantID
	q := r.URL.Query()
	courseID, _ := strconv.ParseInt(q.Get("course"), 10, 64)
	list, err := s.Registrations.List(r.Context(), tenantID, registrations.Filter{
		Status: q.Get("status"), CourseID: courseID, Query: q.Get("q"),
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	counts, err := s.Registrations.Counts(r.Context(), tenantID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"registrations": list, "counts": counts})
}

func (s *Server) handleGetRegistration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := s.Registrations.Get(r.Context(), userFrom(r.Context()).TenantID, id)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleApproveRegistration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u := userFrom(r.Context())
	if s.storeError(w, r, s.Registrations.Approve(r.Context(), u.TenantID, id, u.ID)) {
		return
	}
	s.handleGetRegistration(w, r)
}

func (s *Server) handleRejectRegistration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u := userFrom(r.Context())
	if s.storeError(w, r, s.Registrations.Reject(r.Context(), u.TenantID, id, u.ID, body.Reason)) {
		return
	}
	s.handleGetRegistration(w, r)
}

// handleFile serves an uploaded ID document or receipt to its tenant.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	path, contentType, err := s.Files.Path(r.Context(), userFrom(r.Context()).TenantID, id)
	if s.storeError(w, r, err) {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline")
	// Students' documents: private, and not kept by shared caches.
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", info.ModTime(), f)
}
