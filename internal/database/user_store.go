package database

import "github.com/jackc/pgx/v5/pgxpool"

// UserStore is the PostgreSQL adapter for the public application. Its methods
// are grouped by feature across the user_*_store.go files in this package.
type UserStore struct{ pool *pgxpool.Pool }

func NewUserStore(pool *pgxpool.Pool) *UserStore { return &UserStore{pool: pool} }
