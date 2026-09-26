package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type rankingEventHub struct {
	mu          sync.Mutex
	subscribers map[chan struct{}]struct{}
	shutdown    chan struct{}
	once        sync.Once
}

func newRankingEventHub() *rankingEventHub {
	return &rankingEventHub{subscribers: make(map[chan struct{}]struct{}), shutdown: make(chan struct{})}
}

func (h *rankingEventHub) close() { h.once.Do(func() { close(h.shutdown) }) }

func (h *rankingEventHub) subscribe() (<-chan struct{}, func()) {
	updates := make(chan struct{}, 1)
	h.mu.Lock()
	h.subscribers[updates] = struct{}{}
	h.mu.Unlock()
	return updates, func() {
		h.mu.Lock()
		delete(h.subscribers, updates)
		h.mu.Unlock()
	}
}

func (h *rankingEventHub) publish() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for updates := range h.subscribers {
		select {
		case updates <- struct{}{}:
		default:
		}
	}
}

func (h *AuthHandler) Leaderboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	metric := r.URL.Query().Get("metric")
	if metric == "" {
		metric = "total"
	}
	if metric != "work" && metric != "play" && metric != "total" {
		writeError(w, http.StatusBadRequest, "metric must be work, play, or total")
		return
	}
	direction := r.URL.Query().Get("direction")
	if direction == "" {
		direction = "desc"
	}
	if direction != "asc" && direction != "desc" {
		writeError(w, http.StatusBadRequest, "direction must be asc or desc")
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "page must be a positive number")
			return
		}
		page = parsed
	}
	result, err := h.rankings.Leaderboard(r.Context(), metric, direction, page, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load leaderboard")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

func (h *AuthHandler) RankingEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	updates, unsubscribe := h.rankingEvents.subscribe()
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
		case <-h.rankingEvents.shutdown:
			return
		case <-r.Context().Done():
			return
		case <-updates:
			if _, err := fmt.Fprint(w, "event: ranking\ndata: {}\n\n"); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		}
	}
}
