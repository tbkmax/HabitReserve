package handler

import (
	"fmt"
	"net/http"
)

// Health responds with "OK" to indicate the server is healthy.
func Health(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/health" {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "OK")
}