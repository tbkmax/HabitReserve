package middleware

import "net/http"

// Middleware represents a standard HTTP middleware function.
type Middleware func(http.Handler) http.Handler

// Chain applies middlewares to an http.Handler in the order they are provided.
func Chain(h http.Handler, middlewares ...Middleware) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}
