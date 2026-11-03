package httpapi

import (
	"net/http"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/bot"
)

func (s *Server) handleBotSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.Bot.Settings(r.Context(), userFrom(r.Context()).TenantID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, bot.SettingsInput{Mode: st.Mode, TestPhones: st.TestPhones, Welcome: st.Welcome})
}

func (s *Server) handleUpdateBotSettings(w http.ResponseWriter, r *http.Request) {
	var in bot.SettingsInput
	if !readJSON(w, r, &in) {
		return
	}
	saved, err := s.Bot.UpdateSettings(r.Context(), userFrom(r.Context()).TenantID, in)
	if s.storeError(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePausedChats(w http.ResponseWriter, r *http.Request) {
	chats, err := s.Bot.PausedChats(r.Context(), userFrom(r.Context()).TenantID, time.Now())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": chats})
}

func (s *Server) handleResumeChat(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.storeError(w, r, s.Bot.Resume(r.Context(), userFrom(r.Context()).TenantID, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
