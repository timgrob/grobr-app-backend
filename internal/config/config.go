// Package config reads server settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds the server settings.
type Config struct {
	// Addr is the listen address, from PORT (default 8080).
	Addr string
	// DBDriver is "sqlite" or "postgres", from DB_DRIVER (default sqlite).
	DBDriver string
	// DatabaseURL is the SQLite file path or PostgreSQL URL, from DATABASE_URL
	// (default grobr.db for SQLite).
	DatabaseURL string
	// CORSOrigins lists the browser origins allowed to call the API, from the
	// comma-separated CORS_ALLOWED_ORIGINS (default "*", any origin).
	CORSOrigins []string
}

// FromEnv builds a Config from the environment.
func FromEnv() (Config, error) {
	c := Config{
		Addr:        ":" + getenv("PORT", "8080"),
		DBDriver:    getenv("DB_DRIVER", "sqlite"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	for _, o := range strings.Split(getenv("CORS_ALLOWED_ORIGINS", "*"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.CORSOrigins = append(c.CORSOrigins, o)
		}
	}
	switch c.DBDriver {
	case "sqlite":
		if c.DatabaseURL == "" {
			c.DatabaseURL = "grobr.db"
		}
	case "postgres":
		if c.DatabaseURL == "" {
			return c, fmt.Errorf("config: DATABASE_URL is required when DB_DRIVER=postgres")
		}
	default:
		return c, fmt.Errorf("config: DB_DRIVER must be sqlite or postgres, got %q", c.DBDriver)
	}
	return c, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
