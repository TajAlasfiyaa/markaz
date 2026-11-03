package httpapi

import (
	"encoding/base64"
	"net/http"
	"os"

	"github.com/TajAlasfiyaa/markaz/internal/admin"
	"github.com/TajAlasfiyaa/markaz/internal/billing"
)

func (s *Server) handleSubscription(w http.ResponseWriter, r *http.Request) {
	o, err := s.Billing.Overview(r.Context(), userFrom(r.Context()).TenantID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// receiptBodyLimit fits a base64 receipt of MaxReceiptBytes plus the rest
// of the request.
const receiptBodyLimit = billing.MaxReceiptBytes*4/3 + 64<<10

// handleSubmitPayment takes the receipt as base64 inside JSON, so the
// upload keeps the JSON-only CSRF defence every other write has.
func (s *Server) handleSubmitPayment(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlanID  int64 `json:"plan_id"`
		Months  int   `json:"months"`
		Receipt struct {
			ContentType string `json:"content_type"`
			Data        string `json:"data"`
		} `json:"receipt"`
	}
	if !readJSONLimit(w, r, &body, receiptBodyLimit) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(body.Receipt.Data)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: "invalid", Message: "receipt is not base64", Fields: map[string]string{"receipt": "invalid"}})
		return
	}
	p, err := s.Billing.Submit(r.Context(), userFrom(r.Context()).TenantID, body.PlanID, body.Months, body.Receipt.ContentType, data)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleAdminPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := s.Admin.Plans(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	accounts, err := s.Admin.Accounts(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans, "accounts": accounts})
}

func (s *Server) handleAdminSavePlan(w http.ResponseWriter, r *http.Request) {
	var id int64
	if r.Method == http.MethodPut {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var in admin.PlanInput
	if !readJSON(w, r, &in) {
		return
	}
	p, err := s.Admin.SavePlan(r.Context(), id, in)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleAdminSetAccounts(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Accounts []admin.Account `json:"accounts"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	accounts, err := s.Admin.SetAccounts(r.Context(), body.Accounts)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accounts})
}

func (s *Server) handleAdminPayments(w http.ResponseWriter, r *http.Request) {
	payments, err := s.Admin.Payments(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"payments": payments})
}

func (s *Server) handleAdminApprovePayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.storeError(w, r, s.Admin.ApprovePayment(r.Context(), userFrom(r.Context()).ID, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminRejectPayment(w http.ResponseWriter, r *http.Request) {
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
	if s.storeError(w, r, s.Admin.RejectPayment(r.Context(), userFrom(r.Context()).ID, id, body.Reason)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleAdminReceipt serves a subscription receipt to the platform admin.
func (s *Server) handleAdminReceipt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	path, contentType, err := s.Files.SubscriptionReceiptPath(r.Context(), id)
	if s.storeError(w, r, err) {
		return
	}
	s.serveFile(w, r, path, contentType)
}

// serveFile sends a stored upload: private, inline, and never sniffed into
// another content type.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, path, contentType string) {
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
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", info.ModTime(), f)
}
