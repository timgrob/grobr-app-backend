// Package db opens the database (SQLite or PostgreSQL) and applies migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// Driver names accepted by Open.
const (
	SQLite   = "sqlite"
	Postgres = "postgres"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrations embed.FS

// DB wraps *sql.DB and remembers which dialect it talks to.
type DB struct {
	*sql.DB
	Driver string
}

// Open connects to the database. For SQLite, dsn is a file path or ":memory:";
// for PostgreSQL it is a connection URL such as postgres://user:pass@host/db.
func Open(ctx context.Context, driver, dsn string) (*DB, error) {
	var (
		sqlDB *sql.DB
		err   error
	)
	switch driver {
	case SQLite:
		sqlDB, err = sql.Open("sqlite", sqliteDSN(dsn))
		if err == nil {
			// SQLite allows a single writer; one connection also keeps
			// ":memory:" databases from vanishing between connections.
			sqlDB.SetMaxOpenConns(1)
		}
	case Postgres:
		sqlDB, err = sql.Open("pgx", dsn)
	default:
		return nil, fmt.Errorf("db: unsupported driver %q (use %q or %q)", driver, SQLite, Postgres)
	}
	if err != nil {
		return nil, fmt.Errorf("db: open %s: %w", driver, err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("db: ping %s: %w", driver, err)
	}
	return &DB{DB: sqlDB, Driver: driver}, nil
}

func sqliteDSN(path string) string {
	// Enforce foreign keys on every connection.
	return "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
}

// Migrate applies all pending migrations for the database's dialect.
func (d *DB) Migrate(ctx context.Context) error {
	dir := "migrations/" + d.Driver
	sub, err := fs.Sub(migrations, dir)
	if err != nil {
		return fmt.Errorf("db: migrations: %w", err)
	}
	dialect := goose.DialectSQLite3
	if d.Driver == Postgres {
		dialect = goose.DialectPostgres
	}
	provider, err := goose.NewProvider(dialect, d.DB, sub)
	if err != nil {
		return fmt.Errorf("db: migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("db: migrate up: %w", err)
	}
	return nil
}
