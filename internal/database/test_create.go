package database

import (
	"context"
	"fmt"
	"os"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDatabase() {
	// Connection string (you can also use environment variable)
	// Format: postgres://username:password@host:port/database
	connString := os.Getenv("DATABASE_URL")
	if connString == "" {
		connString = "postgres://postgres:password@localhost:5432/mydb?sslmode=disable"
		slog.Warn("Didn't find database url, use default one")
	}

	// Create connection pool (recommended for web servers)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		slog.Error(fmt.Sprintf("Unable to create connection pool: %v\n", err))
	}
	defer pool.Close()

	// Test connection
	if err := pool.Ping(ctx); err != nil {
		slog.Error(fmt.Sprintf("Unable to ping database: %v\n", err))
	}
	slog.Info("Successfully connected to PostgreSQL")

	// Create users table
	if err := createUsersTable(ctx, pool); err != nil {
		slog.Error(fmt.Sprintf("Failed to create table: %v\n", err))
	}
	slog.Info("Users table created successfully")
}

func createUsersTable(ctx context.Context, pool *pgxpool.Pool) error {
	query := `
		CREATE TABLE IF NOT EXISTS users (
			id         SERIAL PRIMARY KEY,
			email      VARCHAR(255) UNIQUE NOT NULL,
			name       VARCHAR(100) NOT NULL,
			password   TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`

	_, err := pool.Exec(ctx, query)
	return err
}