package admin

import "github.com/jackc/pgx/v5/pgxpool"

// DatabaseStore is the PostgreSQL adapter for the private admin service. Its
// methods are grouped by feature across the *_store.go files in this package.
type DatabaseStore struct{ pool *pgxpool.Pool }

func NewDatabaseStore(pool *pgxpool.Pool) *DatabaseStore { return &DatabaseStore{pool: pool} }
