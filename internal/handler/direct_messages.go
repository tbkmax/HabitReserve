package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/internal/user"
)

type directMessageEvent struct {
	Type    string                         `json:"type"`
	FromID  int64                          `json:"from_id,omitempty"`
	Message *user.DirectMessage            `json:"message,omitempty"`
	Receipt *user.DirectMessageReadReceipt `json:"receipt,omitempty"`
	Typing  *directMessageTyping           `json:"typing,omitempty"`
}

type directMessageTyping struct {
	Active    bool       `json:"active"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

const directMessageTypingTTL = 10 * time.Second

type directMessageEventHub struct {
	mu          sync.Mutex
	subscribers map[int64]map[chan directMessageEvent]struct{}
	shutdown    chan struct{}
	once        sync.Once
}

func newDirectMessageEventHub() *directMessageEventHub {
	return &directMessageEventHub{subscribers: make(map[int64]map[chan directMessageEvent]struct{}), shutdown: make(chan struct{})}
}
func (h *directMessageEventHub) close() { h.once.Do(func() { close(h.shutdown) }) }
func (h *directMessageEventHub) subscribe(id int64) (<-chan directMessageEvent, func()) {
	updates := make(chan directMessageEvent, 32)
	h.mu.Lock()
	if h.subscribers[id] == nil {
		h.subscribers[id] = make(map[chan directMessageEvent]struct{})
	}
	h.subscribers[id][updates] = struct{}{}
	h.mu.Unlock()
	return updates, func() {
		h.mu.Lock()
		delete(h.subscribers[id], updates)
		if len(h.subscribers[id]) == 0 {
			delete(h.subscribers, id)
		}
		h.mu.Unlock()
	}
}
func (h *directMessageEventHub) publish(id int64, event directMessageEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for updates := range h.subscribers[id] {
		select {
		case updates <- event:
		default:
		}
	}
}

func (h *AuthHandler) DMConversations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id := r.Context().Value(userIDContextKey{}).(int64)
	values, err := h.users.DMConversations(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load conversations")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"conversations": values})
}

func (h *AuthHandler) DirectMessages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := r.Context().Value(userIDContextKey{}).(int64)
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/dms/"), "/"), "/")
	otherID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || otherID == 0 || otherID < -1 || otherID == id {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	}
	if otherID == -1 {
		h.systemAnnouncements(w, r, id, parts)
		return
	}
	profile, err := h.users.ProfileByID(r.Context(), otherID)
	if errors.Is(err, user.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load conversation")
		return
	}
	allowed, err := h.users.CanDirectMessage(r.Context(), id, otherID)
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "could not check message permission")
		return
	}

	if len(parts) == 1 && r.Method == http.MethodGet {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		messages, err := h.users.DirectMessages(r.Context(), id, otherID, before, 50)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load messages")
			return
		}
		for index := range messages {
			messages[index].IsMine = messages[index].SenderID == id
		}
		currentProfile, err := h.users.ProfileByID(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load conversation")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": messages, "person": profile, "can_message": allowed, "current_user_id": id, "current_display_name": currentProfile.DisplayName})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPost {
		var input struct {
			Body string `json:"body"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		input.Body = strings.TrimSpace(input.Body)
		if input.Body == "" || len([]rune(input.Body)) > 2000 {
			writeError(w, http.StatusBadRequest, "message must be between 1 and 2000 characters")
			return
		}
		message, err := h.users.CreateDirectMessage(r.Context(), id, otherID, input.Body)
		if errors.Is(err, user.ErrForbidden) {
			writeError(w, http.StatusForbidden, "this user does not allow direct messages from you")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not send message")
			return
		}
		senderMessage := message
		senderMessage.IsMine = true
		recipientMessage := message
		recipientMessage.IsMine = false
		h.dmEvents.publish(id, directMessageEvent{Type: "message", FromID: id, Message: &senderMessage})
		h.dmEvents.publish(otherID, directMessageEvent{Type: "message", FromID: id, Message: &recipientMessage})
		message.IsMine = true
		writeJSON(w, http.StatusCreated, map[string]any{"message": message})
		return
	}
	if len(parts) == 2 && parts[1] == "read" && r.Method == http.MethodPost {
		var input struct {
			UpToMessageID int64 `json:"up_to_message_id"`
		}
		if err := decodeJSON(w, r, &input); err != nil || input.UpToMessageID < 1 {
			writeError(w, http.StatusBadRequest, "up_to_message_id must be a positive message ID")
			return
		}
		receipt, err := h.users.MarkDirectMessagesRead(r.Context(), id, otherID, input.UpToMessageID)
		if errors.Is(err, user.ErrNotFound) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not update read status")
			return
		}
		h.dmEvents.publish(otherID, directMessageEvent{Type: "read", FromID: id, Receipt: &receipt})
		writeJSON(w, http.StatusOK, map[string]any{"receipt": receipt})
		return
	}
	if len(parts) == 2 && parts[1] == "typing" && r.Method == http.MethodPost {
		var input struct {
			Active *bool `json:"active"`
		}
		if err := decodeJSON(w, r, &input); err != nil || input.Active == nil {
			writeError(w, http.StatusBadRequest, "active must be true or false")
			return
		}
		if *input.Active && !allowed {
			writeError(w, http.StatusForbidden, "this user does not allow direct messages from you")
			return
		}
		typing := directMessageTyping{Active: *input.Active}
		if typing.Active {
			expiresAt := time.Now().UTC().Add(directMessageTypingTTL)
			typing.ExpiresAt = &expiresAt
		}
		h.dmEvents.publish(otherID, directMessageEvent{Type: "typing", FromID: id, Typing: &typing})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Allow", "GET, POST")
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func (h *AuthHandler) systemAnnouncements(w http.ResponseWriter, r *http.Request, userID int64, parts []string) {
	if len(parts) == 1 && r.Method == http.MethodGet {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		announcements, err := h.users.SystemAnnouncements(r.Context(), userID, before, 50)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load announcements")
			return
		}
		messages := make([]user.DirectMessage, 0, len(announcements))
		for _, announcement := range announcements {
			messages = append(messages, user.DirectMessage{ID: announcement.ID, SenderID: -1, RecipientID: userID, Body: announcement.Body, CreatedAt: announcement.CreatedAt, ReadAt: announcement.ReadAt})
		}
		currentProfile, err := h.users.ProfileByID(r.Context(), userID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load conversation")
			return
		}
		person := map[string]any{"user_id": -1, "display_name": "Announcement", "accent_color": "#ff7a17", "is_system": true}
		writeJSON(w, http.StatusOK, map[string]any{"messages": messages, "person": person, "can_message": false, "current_user_id": userID, "current_display_name": currentProfile.DisplayName})
		return
	}
	if len(parts) == 2 && parts[1] == "read" && r.Method == http.MethodPost {
		var input struct {
			UpToMessageID int64 `json:"up_to_message_id"`
		}
		if err := decodeJSON(w, r, &input); err != nil || input.UpToMessageID < 1 {
			writeError(w, http.StatusBadRequest, "up_to_message_id must be a positive message ID")
			return
		}
		if err := h.users.MarkSystemAnnouncementsRead(r.Context(), userID, input.UpToMessageID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not update read status")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodPost {
		writeError(w, http.StatusForbidden, "announcements are read-only")
		return
	}
	w.Header().Set("Allow", "GET, POST")
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func (h *AuthHandler) DirectMessageEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id := r.Context().Value(userIDContextKey{}).(int64)
	updates, unsubscribe := h.dmEvents.subscribe(id)
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	if controller.Flush() != nil {
		return
	}
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-h.dmEvents.shutdown:
			return
		case <-r.Context().Done():
			return
		case event := <-updates:
			data, err := json.Marshal(event)
			if err != nil {
				continue
			}
			if _, err = fmt.Fprintf(w, "event: dm\ndata: %s\n\n", data); err != nil {
				return
			}
			if controller.Flush() != nil {
				return
			}
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
				return
			}
			if controller.Flush() != nil {
				return
			}
		}
	}
}
