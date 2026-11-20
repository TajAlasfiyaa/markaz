package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TajAlasfiyaa/markaz/internal/schedule"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

// GroupLister fetches a number's groups from WhatsApp. *wa.Manager
// implements it.
type GroupLister interface {
	Groups(ctx context.Context, deviceID int64) ([]wa.Group, error)
}

// deviceParam reads {id} as one of the signed-in tenant's devices.
func (s *Server) deviceParam(w http.ResponseWriter, r *http.Request) (wa.Device, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "no such device")
		return wa.Device{}, false
	}
	d, err := s.Devices.Get(r.Context(), userFrom(r.Context()).TenantID, id)
	if errors.Is(err, wa.ErrDeviceNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "no such device")
		return wa.Device{}, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return wa.Device{}, false
	}
	return d, true
}

func (s *Server) handleDeviceGroups(w http.ResponseWriter, r *http.Request) {
	d, ok := s.deviceParam(w, r)
	if !ok {
		return
	}
	groups, err := s.Devices.StoredGroups(r.Context(), d.TenantID, d.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

// handleRefreshGroups reads the number's groups from WhatsApp now.
func (s *Server) handleRefreshGroups(w http.ResponseWriter, r *http.Request) {
	d, ok := s.deviceParam(w, r)
	if !ok {
		return
	}
	groups, err := s.Groups.Groups(r.Context(), d.ID)
	if errors.Is(err, wa.ErrNotConnected) {
		writeError(w, http.StatusConflict, "not_connected", "the number is not connected")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.Devices.SaveGroups(r.Context(), d.TenantID, d.ID, groups); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.handleDeviceGroups(w, r)
}

func (s *Server) handleCourseSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := s.Schedule.Course(r.Context(), userFrom(r.Context()).TenantID, id)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleScheduleTarget(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		DeviceID int64  `json:"device_id"`
		GroupJID string `json:"group_jid"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if s.storeError(w, r, s.Schedule.SetTarget(r.Context(), userFrom(r.Context()).TenantID, id, body.DeviceID, body.GroupJID)) {
		return
	}
	s.handleCourseSchedule(w, r)
}

func (s *Server) handleAddScheduled(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in schedule.MessageInput
	if !readJSON(w, r, &in) {
		return
	}
	if _, err := s.Schedule.AddMessage(r.Context(), userFrom(r.Context()).TenantID, id, in); s.storeError(w, r, err) {
		return
	}
	s.handleCourseSchedule(w, r)
}

func (s *Server) handleDefaultSeries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.Schedule.ApplyDefault(r.Context(), userFrom(r.Context()).TenantID, id); s.storeError(w, r, err) {
		return
	}
	s.handleCourseSchedule(w, r)
}

func (s *Server) handleUpdateScheduled(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in schedule.MessageInput
	if !readJSON(w, r, &in) {
		return
	}
	m, err := s.Schedule.UpdateMessage(r.Context(), userFrom(r.Context()).TenantID, id, in)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDeleteScheduled(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.storeError(w, r, s.Schedule.DeleteMessage(r.Context(), userFrom(r.Context()).TenantID, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleResendScheduled(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.storeError(w, r, s.Schedule.Resend(r.Context(), userFrom(r.Context()).TenantID, id, time.Now())) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleScheduleUpcoming(w http.ResponseWriter, r *http.Request) {
	n, err := s.Schedule.Upcoming(r.Context(), userFrom(r.Context()).TenantID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"upcoming": n})
}
