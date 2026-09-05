package database

import (
	"context"
	"errors"
	"fmt"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserStore struct{ pool *pgxpool.Pool }

func NewUserStore(pool *pgxpool.Pool) *UserStore { return &UserStore{pool: pool} }

func (s *UserStore) Create(ctx context.Context, email, passwordHash string) (user.User, error) {
	const query = `INSERT INTO users (email, password_hash) VALUES ($1, $2)
		RETURNING id, email, password_hash, created_at`
	var value user.User
	err := s.pool.QueryRow(ctx, query, email, passwordHash).Scan(
		&value.ID, &value.Email, &value.PasswordHash, &value.CreatedAt,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return user.User{}, user.ErrEmailExists
	}
	if err != nil {
		return user.User{}, fmt.Errorf("create user: %w", err)
	}
	return value, nil
}

func (s *UserStore) ByEmail(ctx context.Context, email string) (user.User, error) {
	return s.queryOne(ctx, `SELECT id, email, password_hash, created_at FROM users WHERE email = $1`, email)
}

func (s *UserStore) ByID(ctx context.Context, id int64) (user.User, error) {
	return s.queryOne(ctx, `SELECT id, email, password_hash, created_at FROM users WHERE id = $1`, id)
}

func (s *UserStore) queryOne(ctx context.Context, query string, argument any) (user.User, error) {
	var value user.User
	err := s.pool.QueryRow(ctx, query, argument).Scan(
		&value.ID, &value.Email, &value.PasswordHash, &value.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("query user: %w", err)
	}
	return value, nil
}
