package handler

import (
	"net/http"
	"strconv"
	"strings"
)

// Announcements serves the signed-in user's durable, read-only product update
// feed. Direct messages intentionally use different routes and data types.
func (h *AuthHandler) Announcements(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID := r.Context().Value(userIDContextKey{}).(int64)
	path := strings.TrimSuffix(r.URL.Path, "/")

	if path == "/api/announcements/unread-count" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		count, err := h.announcements.SystemAnnouncementUnreadCount(r.Context(), userID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load announcement status")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"unread_count": count})
		return
	}

	if path == "/api/announcements/read" {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		var input struct {
			UpToAnnouncementID int64 `json:"up_to_announcement_id"`
		}
		if err := decodeJSON(w, r, &input); err != nil || input.UpToAnnouncementID < 1 {
			writeError(w, http.StatusBadRequest, "up_to_announcement_id must be a positive announcement ID")
			return
		}
		if err := h.announcements.MarkSystemAnnouncementsRead(r.Context(), userID, input.UpToAnnouncementID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not update announcement status")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if path != "/api/announcements" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	values, err := h.announcements.SystemAnnouncements(r.Context(), userID, before, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcements")
		return
	}
	count, err := h.announcements.SystemAnnouncementUnreadCount(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcement status")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcements": values, "unread_count": count})
}
