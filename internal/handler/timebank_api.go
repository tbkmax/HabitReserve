package handler

import (
	"errors"
	"net/http"
	"time"

	"app/internal/user"
)

func (h *AuthHandler) TimeBank(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		state, err := h.timeBanks.TimeBank(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load HabitReserve")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"time_bank": state})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Action                     string     `json:"action"`
		ClientActionAt             *time.Time `json:"client_action_at,omitempty"`
		ExpectedVersion            *int64     `json:"expected_version,omitempty"`
		LegacyClientElapsedSeconds *int64     `json:"client_elapsed_seconds,omitempty"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.Action != "work" && input.Action != "play" && input.Action != "stop" && input.Action != "reset_activity" {
		writeError(w, http.StatusBadRequest, "action must be work, play, stop, or reset_activity")
		return
	}
	if input.ExpectedVersion != nil && *input.ExpectedVersion < 0 {
		writeError(w, http.StatusBadRequest, "expected version must not be negative")
		return
	}
	state, err := h.timeBanks.ApplyTimeBankAction(r.Context(), id, user.TimeBankAction{
		Name: input.Action, ClientActionAt: input.ClientActionAt, ExpectedVersion: input.ExpectedVersion,
	})
	if errors.Is(err, user.ErrTimeBankConflict) {
		writeError(w, http.StatusConflict, "HabitReserve changed on another client; reload and try again")
		return
	}
	if errors.Is(err, user.ErrSuspended) {
		writeError(w, http.StatusUnauthorized, "account unavailable")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update HabitReserve")
		return
	}
	h.timeBankEvents.publish(id, state)
	h.publishFriendProgress(r.Context(), id, state)
	h.rankingEvents.publish()
	writeJSON(w, http.StatusOK, map[string]any{"time_bank": state})
}
