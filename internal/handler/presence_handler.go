package handler

import (
	"net/http"
	"regexp"
	"strings"
)

var presenceClientIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

func (h *AuthHandler) Presence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	clientID := r.URL.Query().Get("client_id")
	leaving := strings.HasSuffix(r.URL.Path, "/leave")
	if !leaving {
		var input struct {
			ClientID string `json:"client_id"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		clientID = input.ClientID
	}
	if !presenceClientIDPattern.MatchString(clientID) {
		writeError(w, http.StatusBadRequest, "invalid presence client")
		return
	}
	var err error
	if leaving {
		err = h.presence.EndPresence(r.Context(), id, clientID)
	} else {
		err = h.presence.HeartbeatPresence(r.Context(), id, clientID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update presence")
		return
	}
	online := true
	if leaving {
		online, err = h.presence.IsOnline(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not update presence")
			return
		}
	}
	h.publishFriendPresence(r.Context(), id, online)
	w.WriteHeader(http.StatusNoContent)
}
