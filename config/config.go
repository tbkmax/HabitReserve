package config

import (
	"os"
)

func Port() string {
	port := os.Getenv("PORT")
	if port == "" {
		return "8080" // default for local development
	}
	return port
}