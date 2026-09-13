package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"

	"app/internal/config"
)

type Server struct {
	httpServer *http.Server
	displayURL string
}

func New(cfg *config.Config, handler http.Handler) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:         cfg.Addr(),
			Handler:      handler,
			ReadTimeout:  cfg.ReadTimeout,
			WriteTimeout: cfg.WriteTimeout,
			IdleTimeout:  cfg.IdleTimeout,
		},
		displayURL: browserURL(cfg.Host, cfg.Port),
	}
}

func (s *Server) Start() {
	go func() {
		slog.Info("Server is running", "url", s.displayURL, "listen_addr", s.httpServer.Addr)
		if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Server ListenAndServe error", "error", err)
		}
	}()
}

func browserURL(host, port string) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func (s *Server) Stop(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}
