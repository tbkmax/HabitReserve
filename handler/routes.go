package handler

import "net/http"

// NewMux creates and returns a fully configured ServeMux.
// This is the single place that knows about all routes.
func NewMux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.Handle("/", TimeBankServer())
	mux.HandleFunc("/charts", Charts)

	mux.HandleFunc("/hello", Hello)

	return mux
}