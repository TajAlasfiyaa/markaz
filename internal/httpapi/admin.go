package httpapi

import (
	"net/http"
)

func (s *Server) handleAdminTenants(w http.ResponseWriter, r *http.Request) {
	tenants, err := s.Admin.Tenants(r.Context(), r.URL.Query().Get("filter"))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

func (s *Server) handleAdminTenant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	t, err := s.Admin.Tenant(r.Context(), id)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleAdminSetStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if s.storeError(w, r, s.Admin.SetStatus(r.Context(), userFrom(r.Context()).ID, id, body.Status)) {
		return
	}
	s.handleAdminTenant(w, r)
}

func (s *Server) handleAdminGrant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Module string `json:"module"`
		Days   int    `json:"days"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if _, err := s.Admin.Grant(r.Context(), userFrom(r.Context()).ID, id, body.Module, body.Days); s.storeError(w, r, err) {
		return
	}
	s.handleAdminTenant(w, r)
}

func (s *Server) handleAdminOwnerPhone(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		OwnerPhone string `json:"owner_phone"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if _, err := s.Admin.SetOwnerPhone(r.Context(), userFrom(r.Context()).ID, id, body.OwnerPhone); s.storeError(w, r, err) {
		return
	}
	s.handleAdminTenant(w, r)
}

func (s *Server) handleAdminDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.Admin.Devices(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}
