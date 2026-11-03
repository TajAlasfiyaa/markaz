package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/TajAlasfiyaa/markaz/internal/account"
)

const sessionCookie = "markaz_session"

type ctxKey struct{}

func userFrom(ctx context.Context) account.User {
	u, _ := ctx.Value(ctxKey{}).(account.User)
	return u
}

type meResponse struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	TenantName   string `json:"tenant_name"`
	TenantStatus string `json:"tenant_status"`
}

func toMe(u account.User) meResponse {
	return meResponse{ID: u.ID, Email: u.Email, Role: u.Role, TenantName: u.TenantName, TenantStatus: u.TenantStatus}
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CenterName string `json:"center_name"`
		OwnerPhone string `json:"owner_phone"`
		Email      string `json:"email"`
		Password   string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, err := s.Accounts.Signup(r.Context(), account.SignupInput{
		CenterName: body.CenterName, OwnerPhone: body.OwnerPhone, Email: body.Email, Password: body.Password,
	}, s.Config.IsDev())
	var verr *account.ValidationError
	switch {
	case errors.As(err, &verr):
		writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: "invalid", Message: "check the highlighted fields", Fields: verr.Fields})
		return
	case errors.Is(err, account.ErrEmailTaken):
		writeJSON(w, http.StatusConflict, apiError{Error: "email_taken", Message: "email already registered", Fields: map[string]string{"email": "taken"}})
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	if !s.startSession(w, r, u) {
		return
	}
	writeJSON(w, http.StatusCreated, toMe(u))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	u, err := s.Accounts.Authenticate(r.Context(), body.Email, body.Password)
	if errors.Is(err, account.ErrInvalidCredentials) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "wrong email or password")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !s.startSession(w, r, u) {
		return
	}
	writeJSON(w, http.StatusOK, toMe(u))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.Accounts.DeleteSession(r.Context(), c.Value); err != nil {
			s.internalError(w, r, err)
			return
		}
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toMe(userFrom(r.Context())))
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u account.User) bool {
	token, err := s.Accounts.CreateSession(r.Context(), u.ID, s.Config.SessionTTL)
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	s.setCookie(w, token, int(s.Config.SessionTTL.Seconds()))
	return true
}

func (s *Server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   !s.Config.IsDev(),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "sign in first")
			return
		}
		u, err := s.Accounts.SessionUser(r.Context(), c.Value)
		if errors.Is(err, account.ErrNoSession) {
			s.setCookie(w, "", -1)
			writeError(w, http.StatusUnauthorized, "unauthenticated", "session expired")
			return
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

// requireTenant admits users who belong to a center. Platform admins have
// none, so they cannot reach center pages by accident.
func requireTenant(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r.Context()).TenantID == 0 {
			writeError(w, http.StatusForbidden, "forbidden", "center accounts only")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireRole admits users with the given role.
func requireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if userFrom(r.Context()).Role != role {
				writeError(w, http.StatusForbidden, "forbidden", "not allowed")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Error("request failed", "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "something went wrong")
}
