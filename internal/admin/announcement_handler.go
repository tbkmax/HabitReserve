package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (h *Handler) announcements(w http.ResponseWriter, r *http.Request) {
	values, err := h.announcementStore.Announcements(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcements")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcements": values})
}

func (h *Handler) createAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanManageAnnouncements() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	var input struct {
		Body         string     `json:"body"`
		Status       string     `json:"status"`
		PublishAt    *time.Time `json:"publish_at"`
		ExpiresAt    *time.Time `json:"expires_at"`
		Confirmation string     `json:"confirmation"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Body = strings.TrimSpace(input.Body)
	if len([]rune(input.Body)) < 1 || len([]rune(input.Body)) > 2000 {
		writeError(w, http.StatusBadRequest, "message must be between 1 and 2000 characters")
		return
	}
	if input.Status != "draft" && input.Status != "scheduled" && input.Status != "published" {
		writeError(w, http.StatusBadRequest, "status must be draft, scheduled, or published")
		return
	}
	now := time.Now()
	if input.Status == "scheduled" && (input.PublishAt == nil || !input.PublishAt.After(now)) {
		writeError(w, http.StatusBadRequest, "scheduled announcements require a future publish time")
		return
	}
	if input.Status != "scheduled" {
		input.PublishAt = nil
	}
	if input.Status == "published" && input.Confirmation != "PUBLISH TO ALL" {
		writeError(w, http.StatusBadRequest, "type PUBLISH TO ALL to confirm")
		return
	}
	if input.ExpiresAt != nil {
		start := now
		if input.PublishAt != nil {
			start = *input.PublishAt
		}
		if !input.ExpiresAt.After(start) {
			writeError(w, http.StatusBadRequest, "expiry must be after publication")
			return
		}
	}
	reqID := requestID()
	value, err := h.announcementStore.CreateAnnouncement(r.Context(), actor, AnnouncementInput{Body: input.Body, Status: input.Status, PublishAt: input.PublishAt, ExpiresAt: input.ExpiresAt}, reqID)
	if errors.Is(err, ErrForbidden) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	if err != nil {
		slog.Error("could not create system announcement", "request_id", reqID, "error", err)
		writeError(w, http.StatusInternalServerError, "could not create announcement")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"announcement": value})
}

func (h *Handler) cancelAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanManageAnnouncements() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid announcement id")
		return
	}
	err = h.announcementStore.CancelAnnouncement(r.Context(), actor, id, requestID())
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "announcement not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not cancel announcement")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

func (h *Handler) publishAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanManageAnnouncements() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid announcement id")
		return
	}
	var input struct {
		Confirmation string `json:"confirmation"`
	}
	if err := decodeJSON(w, r, &input); err != nil || input.Confirmation != "PUBLISH TO ALL" {
		writeError(w, http.StatusBadRequest, "type PUBLISH TO ALL to confirm")
		return
	}
	err = h.announcementStore.PublishAnnouncement(r.Context(), actor, id, requestID())
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "draft announcement not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not publish announcement")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "published"})
}
