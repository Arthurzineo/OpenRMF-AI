package database

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultMaxConns        int32 = 20
	defaultMinConns        int32 = 2
	defaultMaxConnLifetime       = 30 * time.Minute
	defaultMaxConnIdleTime       = 10 * time.Minute
	pingTimeout                  = 5 * time.Second
)

type Option func(*pgxpool.Config)

func New(ctx context.Context, databaseURL string, opts ...Option) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("parse database config")
	}

	cfg.MaxConns = defaultMaxConns
	cfg.MinConns = defaultMinConns
	cfg.MaxConnLifetime = defaultMaxConnLifetime
	cfg.MaxConnIdleTime = defaultMaxConnIdleTime

	for _, opt := range opts {
		opt(cfg)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}

	slog.Info("database connection ready",
		"host", cfg.ConnConfig.Host,
		"database", cfg.ConnConfig.Database,
		"user", cfg.ConnConfig.User,
	)

	return pool, nil
}

func WithMaxConns(n int32) Option {
	return func(cfg *pgxpool.Config) {
		if n <= 0 {
			return
		}

		cfg.MaxConns = n
		if cfg.MinConns > n {
			cfg.MinConns = n
		}
	}
}

func WithMaxConnLifetime(d time.Duration) Option {
	return func(cfg *pgxpool.Config) {
		if d <= 0 {
			return
		}

		cfg.MaxConnLifetime = d
	}
}
