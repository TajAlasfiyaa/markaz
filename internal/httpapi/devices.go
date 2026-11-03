package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/skip2/go-qrcode"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	devices, err := s.Devices.List(r.Context(), u.TenantID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role string `json:"role"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Role != wa.RoleRegistration && body.Role != wa.RoleMarketing {
		writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: "invalid", Message: "unknown role", Fields: map[string]string{"role": "registration or marketing"}})
		return
	}
	d, err := s.Devices.Create(r.Context(), userFrom(r.Context()).TenantID, body.Role)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// handlePairDevice streams pairing QR codes as server-sent events:
// "qr" events carry {"image": <PNG data URL>, "expires_in": seconds},
// then one "success" or "error" event ends the stream.
func (s *Server) handlePairDevice(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	if u.TenantStatus != account.TenantActive {
		writeError(w, http.StatusForbidden, "tenant_inactive", "the account is not active yet")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "no such device")
		return
	}
	updates, err := s.Pairer.Pair(r.Context(), u.TenantID, id)
	switch {
	case errors.Is(err, wa.ErrDeviceNotFound):
		writeError(w, http.StatusNotFound, "not_found", "no such device")
		return
	case errors.Is(err, wa.ErrAlreadyLinked):
		writeError(w, http.StatusConflict, "already_linked", "this device already has a linked number")
		return
	case errors.Is(err, wa.ErrLeaseHeld):
		writeError(w, http.StatusConflict, "busy", "this device is being linked elsewhere")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}

	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	for upd := range updates {
		var event string
		var data any
		switch upd.Kind {
		case "code":
			png, err := qrcode.Encode(upd.Code, qrcode.Medium, 320)
			if err != nil {
				s.Log.Error("render qr", "err", err)
				continue
			}
			event = "qr"
			data = map[string]any{
				"image":      "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
				"expires_in": int(upd.Timeout.Seconds()),
			}
		case "success":
			event, data = "success", map[string]any{}
		default:
			event, data = "error", map[string]string{"message": upd.Message}
		}
		payload, _ := json.Marshal(data)
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
			return
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}
