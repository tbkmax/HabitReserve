package handler

import (
	"context"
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

type friendProgress struct {
	UserID   int64               `json:"user_id"`
	TimeBank *user.TimeBankState `json:"time_bank,omitempty"`
	Online   *bool               `json:"online,omitempty"`
}

type friendEventHub struct {
	mu          sync.Mutex
	subscribers map[int64]map[chan friendProgress]struct{}
	shutdown    chan struct{}
	once        sync.Once
}

func newFriendEventHub() *friendEventHub {
	return &friendEventHub{subscribers: make(map[int64]map[chan friendProgress]struct{}), shutdown: make(chan struct{})}
}

func (h *friendEventHub) close() { h.once.Do(func() { close(h.shutdown) }) }

func (h *friendEventHub) subscribe(userID int64) (<-chan friendProgress, func()) {
	updates := make(chan friendProgress, 8)
	h.mu.Lock()
	if h.subscribers[userID] == nil {
		h.subscribers[userID] = make(map[chan friendProgress]struct{})
	}
	h.subscribers[userID][updates] = struct{}{}
	h.mu.Unlock()
	return updates, func() {
		h.mu.Lock()
		delete(h.subscribers[userID], updates)
		if len(h.subscribers[userID]) == 0 {
			delete(h.subscribers, userID)
		}
		h.mu.Unlock()
	}
}

func (h *friendEventHub) publish(userID int64, update friendProgress) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for channel := range h.subscribers[userID] {
		select {
		case channel <- update:
		default:
			select {
			case <-channel:
			default:
			}
			select {
			case channel <- update:
			default:
			}
		}
	}
}

func (h *AuthHandler) publishFriendProgress(ctx context.Context, userID int64, state user.TimeBankState) {
	friendIDs, err := h.friends.FriendIDs(ctx, userID)
	if err != nil {
		return
	}
	update := friendProgress{UserID: userID, TimeBank: &state}
	for _, friendID := range friendIDs {
		h.friendEvents.publish(friendID, update)
	}
}

func (h *AuthHandler) publishFriendPresence(ctx context.Context, userID int64, online bool) {
	friendIDs, err := h.friends.FriendIDs(ctx, userID)
	if err != nil {
		return
	}
	update := friendProgress{UserID: userID, Online: &online}
	for _, friendID := range friendIDs {
		h.friendEvents.publish(friendID, update)
	}
}

func (h *AuthHandler) Friends(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) > 40 {
		writeError(w, http.StatusBadRequest, "search must be at most 40 characters")
		return
	}
	if query != "" && !h.abuse.allowAPI(w, r, h.abuse.config.FriendSearch, strconv.FormatInt(id, 10)) {
		return
	}
	friends, err := h.friends.Friends(r.Context(), id, query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load friends")
		return
	}
	account, err := h.accounts.ByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": friends, "can_send_messages": !account.IsDemo})
}

func (h *AuthHandler) FriendAction(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/friends/"), "/"), "/")
	otherID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || otherID < 1 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPost {
		if id == otherID {
			writeError(w, http.StatusBadRequest, "you cannot add yourself")
			return
		}
		err = h.friends.RequestFriend(r.Context(), id, otherID)
		if errors.Is(err, user.ErrNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		if errors.Is(err, user.ErrConflict) {
			writeError(w, http.StatusConflict, "friend request already exists")
			return
		}
		if errors.Is(err, user.ErrForbidden) {
			writeError(w, http.StatusForbidden, "this user is not accepting friend requests")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not send friend request")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"status": "outgoing"})
		return
	}
	if len(parts) == 2 && parts[1] == "accept" && r.Method == http.MethodPost {
		err = h.friends.AcceptFriend(r.Context(), id, otherID)
		if errors.Is(err, user.ErrNotFound) {
			writeError(w, http.StatusNotFound, "incoming request not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not accept friend request")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "friend"})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodDelete {
		err = h.friends.DeleteFriend(r.Context(), id, otherID)
		if errors.Is(err, user.ErrNotFound) {
			writeError(w, http.StatusNotFound, "friendship not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not remove friend")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Allow", "POST, DELETE")
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func (h *AuthHandler) FriendEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	updates, unsubscribe := h.friendEvents.subscribe(id)
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	if err := controller.Flush(); err != nil {
		return
	}
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-h.friendEvents.shutdown:
			return
		case <-r.Context().Done():
			return
		case update := <-updates:
			if _, err := h.accounts.ByID(r.Context(), id); err != nil {
				return
			}
			data, err := json.Marshal(update)
			if err != nil {
				continue
			}
			eventName := "progress"
			if update.Online != nil {
				eventName = "presence"
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, data); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		case <-keepAlive.C:
			if _, err := h.accounts.ByID(r.Context(), id); err != nil {
				return
			}
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		}
	}
}
