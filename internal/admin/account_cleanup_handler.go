package admin

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"app/internal/accountcleanup"
)

func (h *Handler) accountPolicy(w http.ResponseWriter, r *http.Request) {
	value, err := h.cleanupStore.AccountPolicy(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account cleanup policy")
		return
	}
	h.writeAccountPolicy(w, value)
}

func (h *Handler) updateAccountPolicy(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !Can(actor.Role, CapPolicyManage) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	var input accountcleanup.Policy
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.InactivityDays < 30 || input.InactivityDays > 3650 {
		writeError(w, http.StatusBadRequest, "inactivity period must be between 30 and 3650 days")
		return
	}
	if err := h.cleanupStore.UpdateAccountPolicy(r.Context(), actor, input, requestID()); err != nil {
		if errors.Is(err, ErrForbidden) {
			writeError(w, http.StatusForbidden, "permission denied")
		} else {
			writeError(w, http.StatusInternalServerError, "could not update account cleanup policy")
		}
		return
	}
	value, err := h.cleanupStore.AccountPolicy(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account cleanup policy")
		return
	}
	h.writeAccountPolicy(w, value)
}

func (h *Handler) accountCleanupPreview(w http.ResponseWriter, r *http.Request) {
	value, err := h.cleanupStore.AccountCleanupPreview(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not preview account cleanup")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": value.Enabled, "execution_enabled": h.cleanupExecutionEnabled,
		"inactivity_days": value.InactivityDays, "eligible": value.Eligible,
		"deleted": value.Deleted, "ran_at": value.RanAt,
	})
}

func (h *Handler) writeAccountPolicy(w http.ResponseWriter, value accountcleanup.Policy) {
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": value.Enabled, "execution_enabled": h.cleanupExecutionEnabled,
		"inactivity_days": value.InactivityDays, "updated_at": value.UpdatedAt,
	})
}
func (h *Handler) whitelist(w http.ResponseWriter, r *http.Request) {
	value, err := h.cleanupStore.Whitelist(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account whitelist")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": value})
}

func (h *Handler) addWhitelist(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !Can(actor.Role, CapWhitelistManage) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	var input struct {
		UserID int64  `json:"user_id"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.UserID < 1 || strings.TrimSpace(input.Reason) == "" {
		writeError(w, http.StatusBadRequest, "user_id and reason are required")
		return
	}
	err := h.cleanupStore.AddWhitelist(r.Context(), actor, input.UserID, input.Reason, requestID())
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, ErrProtectedUser):
		writeError(w, http.StatusForbidden, "demo accounts are always protected")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) removeWhitelist(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !Can(actor.Role, CapWhitelistManage) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	err = h.cleanupStore.RemoveWhitelist(r.Context(), actor, id, requestID())
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "whitelist entry not found")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "could not remove whitelist entry")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
