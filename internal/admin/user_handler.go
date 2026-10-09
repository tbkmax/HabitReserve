package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	appauth "app/internal/auth"
)

func (h *Handler) users(w http.ResponseWriter, r *http.Request) {
	page := positiveInt(r.URL.Query().Get("page"), 1)
	pageSize := positiveInt(r.URL.Query().Get("page_size"), 20)
	if pageSize > 100 {
		pageSize = 100
	}
	sort := r.URL.Query().Get("sort")
	if sort != "id" && sort != "created" && sort != "status" {
		sort = "created"
	}
	direction := strings.ToLower(r.URL.Query().Get("direction"))
	if direction != "asc" && direction != "desc" {
		direction = "desc"
	}
	result, err := h.userStore.Users(r.Context(), r.URL.Query().Get("search"), page, pageSize, sort, direction)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load users")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) deletionPreview(w http.ResponseWriter, r *http.Request) {
	administrator := administratorFromContext(r.Context())
	if !administrator.CanDeleteUsers() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	preview, err := h.userStore.DeletionPreview(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not preview deletion")
		return
	}
	preview.DeletionEnabled = h.deletionEnabled
	writeJSON(w, http.StatusOK, preview)
}

func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	administrator := administratorFromContext(r.Context())
	requestID := requestID()
	if !administrator.CanDeleteUsers() {
		h.auditDeletionFailure(r.Context(), administrator, nil, "", "permission denied", requestID)
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	if !h.deletionEnabled {
		h.auditDeletionFailure(r.Context(), administrator, nil, "", "disabled by deployment policy", requestID)
		writeError(w, http.StatusServiceUnavailable, "permanent deletion is disabled by deployment policy")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		h.auditDeletionFailure(r.Context(), administrator, nil, "", "invalid user id", requestID)
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	var input struct {
		Username string `json:"username"`
		Reason   string `json:"reason"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		h.auditDeletionFailure(r.Context(), administrator, &id, "", "invalid request body", requestID)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Username == "" || utf8.RuneCountInString(input.Reason) < 8 || utf8.RuneCountInString(input.Reason) > 500 || input.Password == "" {
		h.auditDeletionFailure(r.Context(), administrator, &id, input.Username, "validation failed", requestID)
		writeError(w, http.StatusBadRequest, "username, administrator password, and a reason of 8 to 500 characters are required")
		return
	}
	passwordValid := appauth.CheckPassword(administrator.PasswordHash, input.Password)
	reauthResult := "failure"
	if passwordValid {
		reauthResult = "success"
	}
	if err := h.auditStore.RecordAudit(r.Context(), AuditEvent{ActorID: &administrator.ID, ActorLabel: administrator.Email, Action: "admin.reauthentication", TargetType: "user", TargetID: &id, TargetLabel: input.Username, Result: reauthResult, RequestID: requestID}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not record re-authentication")
		return
	}
	if !passwordValid {
		h.auditDeletionFailure(r.Context(), administrator, &id, input.Username, "reauthentication failed", requestID)
		writeError(w, http.StatusUnauthorized, "administrator password is incorrect")
		return
	}
	err = h.userStore.ScheduleUserDeletion(r.Context(), administrator, id, input.Username, input.Reason, requestID)
	if err != nil {
		h.auditDeletionFailure(r.Context(), administrator, &id, input.Username, input.Reason, requestID)
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, ErrConfirmation):
		writeError(w, http.StatusBadRequest, "username does not match")
	case errors.Is(err, ErrProtectedUser):
		writeError(w, http.StatusForbidden, "protected demo accounts cannot be deleted")
	case errors.Is(err, ErrStatusConflict):
		writeError(w, http.StatusConflict, "deletion is already pending")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		slog.Error("admin deletion failed", "request_id", requestID, "error", err)
		writeError(w, http.StatusInternalServerError, "could not delete user")
	default:
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "scheduled", "grace_days": 7, "request_id": requestID})
	}
}

func (h *Handler) suspendUser(w http.ResponseWriter, r *http.Request) { h.changeUserStatus(w, r, true) }
func (h *Handler) restoreUser(w http.ResponseWriter, r *http.Request) {
	h.changeUserStatus(w, r, false)
}

func (h *Handler) changeUserStatus(w http.ResponseWriter, r *http.Request, suspend bool) {
	actor := administratorFromContext(r.Context())
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if utf8.RuneCountInString(input.Reason) < 8 || utf8.RuneCountInString(input.Reason) > 500 {
		writeError(w, http.StatusBadRequest, "reason must be 8 to 500 characters")
		return
	}
	requestID := requestID()
	if suspend {
		err = h.userStore.SuspendUser(r.Context(), actor, id, input.Reason, requestID)
	} else {
		err = h.userStore.RestoreUser(r.Context(), actor, id, input.Reason, requestID)
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, ErrProtectedUser):
		writeError(w, http.StatusForbidden, "protected demo accounts cannot be changed")
	case errors.Is(err, ErrStatusConflict):
		writeError(w, http.StatusConflict, "account status changed; refresh and retry")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		slog.Error("admin account status update failed", "request_id", requestID, "error", err)
		writeError(w, http.StatusInternalServerError, "could not update account status")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"status": "updated", "request_id": requestID})
	}
}

func (h *Handler) setSelfDeletionPermission(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	var input struct {
		Allowed *bool  `json:"allowed"`
		Reason  string `json:"reason"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Allowed == nil || utf8.RuneCountInString(input.Reason) < 8 || utf8.RuneCountInString(input.Reason) > 500 {
		writeError(w, http.StatusBadRequest, "allowed and a reason of 8 to 500 characters are required")
		return
	}
	actor := administratorFromContext(r.Context())
	requestID := requestID()
	err = h.userStore.SetSelfDeletionPermission(r.Context(), actor, id, *input.Allowed, input.Reason, requestID)
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, ErrStatusConflict):
		writeError(w, http.StatusConflict, "permission changed; refresh and retry")
	case errors.Is(err, ErrProtectedUser):
		writeError(w, http.StatusForbidden, "protected demo accounts cannot be changed")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		slog.Error("self-deletion permission update failed", "request_id", requestID, "error", err)
		writeError(w, http.StatusInternalServerError, "could not update deletion permission")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"can_self_delete": *input.Allowed, "request_id": requestID})
	}
}
