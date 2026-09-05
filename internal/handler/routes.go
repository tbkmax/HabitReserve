package handler

import "net/http"

// NewMux creates and returns a fully configured ServeMux.
// This is the single place that knows about all routes.
func NewMux(authHandlers ...*AuthHandler) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/hello", Hello)
	mux.HandleFunc("/charts", Charts)
	mux.HandleFunc("/health", Health)
	if len(authHandlers) > 0 && authHandlers[0] != nil {
		auth := authHandlers[0]
		mux.HandleFunc("/register", auth.Register)
		mux.HandleFunc("/login", auth.Login)
		mux.Handle("/me", auth.Authenticate(http.HandlerFunc(auth.Me)))
	}
	mux.Handle("/", TimeBankServer())

	return mux
}
