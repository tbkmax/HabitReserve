package handler

import "net/http"

// NewMux creates and returns a fully configured ServeMux.
// This is the single place that knows about all routes.
func NewMux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/hello", Hello)
	mux.HandleFunc("/charts", Charts)
	mux.HandleFunc("/health", Health)
	mux.Handle("/", TimeBankServer())

	return mux
}