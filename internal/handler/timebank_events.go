package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"app/internal/user"
)

type timeBankEventHub struct {
	mu           sync.Mutex
	subscribers  map[int64]map[chan user.TimeBankState]struct{}
	shutdown     chan struct{}
	shutdownOnce sync.Once
}

func newTimeBankEventHub() *timeBankEventHub {
	return &timeBankEventHub{
		subscribers: make(map[int64]map[chan user.TimeBankState]struct{}),
		shutdown:    make(chan struct{}),
	}
}

func (h *timeBankEventHub) close() {
	h.shutdownOnce.Do(func() { close(h.shutdown) })
}

// CloseEventStreams disconnects live browser sync streams during server shutdown.
// It does not change the stored time-bank state or stop a running timer.
func (h *AuthHandler) CloseEventStreams() {
	h.timeBankEvents.close()
	h.friendEvents.close()
	h.rankingEvents.close()
	h.dmEvents.close()
}

func (h *timeBankEventHub) subscribe(userID int64) (<-chan user.TimeBankState, func()) {
	updates := make(chan user.TimeBankState, 1)
	h.mu.Lock()
	if h.subscribers[userID] == nil {
		h.subscribers[userID] = make(map[chan user.TimeBankState]struct{})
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

func (h *timeBankEventHub) publish(userID int64, state user.TimeBankState) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for updates := range h.subscribers[userID] {
		select {
		case updates <- state:
		default:
			// A slow page only needs the newest authoritative state.
			select {
			case <-updates:
			default:
			}
			select {
			case updates <- state:
			default:
			}
		}
	}
}

func (h *AuthHandler) TimeBankEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	userID, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	updates, unsubscribe := h.timeBankEvents.subscribe(userID)
	defer unsubscribe()
	state, err := h.timeBanks.TimeBank(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load HabitReserve")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	// Streaming responses are intentionally long-lived; regular API responses
	// remain protected by the server's WriteTimeout.
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})
	if err := writeTimeBankEvent(w, state); err != nil {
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
		case state := <-updates:
			if _, err := h.accounts.ByID(r.Context(), userID); err != nil {
				return
			}
			if err := writeTimeBankEvent(w, state); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		case <-keepAlive.C:
			if _, err := h.accounts.ByID(r.Context(), userID); err != nil {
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

func writeTimeBankEvent(w http.ResponseWriter, state user.TimeBankState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: state\ndata: %s\n\n", data)
	return err
}
