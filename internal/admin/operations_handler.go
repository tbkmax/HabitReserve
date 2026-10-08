package admin

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	value, err := h.operationsStore.Overview(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load overview")
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) userDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	value, err := h.userStore.UserDetail(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load user")
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func adminPageParams(r *http.Request) (int, int) {
	page := positiveInt(r.URL.Query().Get("page"), 1)
	pageSize := positiveInt(r.URL.Query().Get("page_size"), 20)
	if page > 1_000_000 {
		page = 1_000_000
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func (h *Handler) jobs(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	if state != "" && state != "running" && state != "succeeded" && state != "failed" {
		writeError(w, http.StatusBadRequest, "invalid job state")
		return
	}
	page, pageSize := adminPageParams(r)
	value, err := h.operationsStore.Jobs(r.Context(), page, pageSize, state)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load jobs")
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) auditEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, pageSize := adminPageParams(r)
	filter := AuditFilter{
		Actor: strings.TrimSpace(query.Get("actor")), Action: strings.TrimSpace(query.Get("action")),
		Target: strings.TrimSpace(query.Get("target")), Result: query.Get("result"),
		RequestID: strings.TrimSpace(query.Get("request_id")), Page: page, PageSize: pageSize,
	}
	if filter.Result != "" && filter.Result != "success" && filter.Result != "failure" {
		writeError(w, http.StatusBadRequest, "invalid audit result")
		return
	}
	for _, value := range []string{filter.Actor, filter.Action, filter.Target, filter.RequestID} {
		if len(value) > 120 {
			writeError(w, http.StatusBadRequest, "audit filter is too long")
			return
		}
	}
	if from := query.Get("from"); from != "" {
		parsed, err := time.Parse("2006-01-02", from)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid from date")
			return
		}
		filter.From = &parsed
	}
	if to := query.Get("to"); to != "" {
		parsed, err := time.Parse("2006-01-02", to)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid to date")
			return
		}
		exclusive := AuditToExclusive(parsed)
		filter.To = &exclusive
	}
	if filter.From != nil && filter.To != nil && !filter.From.Before(*filter.To) {
		writeError(w, http.StatusBadRequest, "from date must be on or before to date")
		return
	}
	value, err := h.auditStore.AuditEvents(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load audit log")
		return
	}
	writeJSON(w, http.StatusOK, value)
}
