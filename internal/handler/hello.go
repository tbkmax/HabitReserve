// hello.go
package handler

import (
	"fmt"
	"log/slog"
	"net/http"
)

// hello responds to the client with a text message
func Hello(w http.ResponseWriter, r *http.Request) {
	// Only respond to exactly "/hello"
	if r.URL.Path != "/hello" {
		http.NotFound(w, r)
		return
	}
	fmt.Fprint(w, "Hello, World!")
	slog.Info("Hello, World!")
}
