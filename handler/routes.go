package handler

import "net/http"

// NewMux creates and returns a fully configured ServeMux.
// This is the single place that knows about all routes.
func NewMux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/hello", Hello)
	// later you just add more lines here:
	// mux.HandleFunc("/users", Users)
	// mux.HandleFunc("/health", Health)

	return mux
}