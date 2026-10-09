package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"app/internal/user"
)

var timeBankActionIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (h *AuthHandler) TimeBankV2(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		state, err := h.timeBanks.TimeBankV2(r.Context(), id)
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
		Action          string     `json:"action"`
		ActionID        string     `json:"action_id"`
		ClientActionAt  *time.Time `json:"client_action_at,omitempty"`
		ExpectedVersion *int64     `json:"expected_version"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.Action != "work" && input.Action != "play" && input.Action != "stop" && input.Action != "reset_activity" {
		writeError(w, http.StatusBadRequest, "action must be work, play, stop, or reset_activity")
		return
	}
	if !timeBankActionIDPattern.MatchString(input.ActionID) {
		writeError(w, http.StatusBadRequest, "action_id must be a UUID")
		return
	}
	if input.ExpectedVersion == nil || *input.ExpectedVersion < 0 {
		writeError(w, http.StatusBadRequest, "expected_version must be a non-negative integer")
		return
	}
	result, err := h.timeBanks.ApplyTimeBankActionV2(r.Context(), id, user.TimeBankV2Action{
		ID: input.ActionID, Name: input.Action, ClientActionAt: input.ClientActionAt,
		ExpectedVersion: input.ExpectedVersion,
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
	// A replay has the same version and receipt. Publishing is harmless and
	// lets a reconnecting subscriber find the latest state.
	legacy := user.TimeBankState{
		BalanceSeconds: result.State.BalanceMilliseconds / 1000,
		Mode:           result.State.Mode, ActivityMode: result.State.ActivityMode,
		ActivityElapsedSeconds: result.State.ActivityMilliseconds / 1000,
		AnchorAt:               result.State.BoundaryAt, ServerNow: result.State.SampledAt,
		Version: result.State.Version,
	}
	if result.State.ActivityStartedAt != nil {
		legacy.ActivityStartedAt = *result.State.ActivityStartedAt
	}
	h.timeBankEvents.publish(id, legacy)
	h.rankingEvents.publish()
	writeJSON(w, http.StatusOK, result)
	go func() {
		fanoutContext, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		h.publishFriendProgress(fanoutContext, id, legacy)
	}()
}

func (h *AuthHandler) TimeBankV2Events(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	updates, unsubscribe := h.timeBankEvents.subscribe(id)
	defer unsubscribe()
	state, err := h.timeBanks.TimeBankV2(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load HabitReserve")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})
	if err := writeTimeBankV2Event(w, state); err != nil {
		return
	}
	if err := controller.Flush(); err != nil {
		return
	}
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-h.timeBankEvents.shutdown:
			return
		case <-r.Context().Done():
			return
		case <-updates:
			if _, err := h.accounts.ByID(r.Context(), id); err != nil {
				return
			}
			state, err := h.timeBanks.TimeBankV2(r.Context(), id)
			if err != nil || writeTimeBankV2Event(w, state) != nil || controller.Flush() != nil {
				return
			}
		case <-keepAlive.C:
			if _, err := h.accounts.ByID(r.Context(), id); err != nil {
				return
			}
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || controller.Flush() != nil {
				return
			}
		}
	}
}

func writeTimeBankV2Event(w http.ResponseWriter, state user.TimeBankV2State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: state\ndata: %s\n\n", data)
	return err
}
