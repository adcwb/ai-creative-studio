// Package postgres manages PostgreSQL connection pooling and embedded SQL migrations.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultMaxConns int32 = 16
	minMaxConns     int32 = 1
	maxMaxConns     int32 = 256
)

var (
	ErrMissingDatabaseURL = errors.New("DATABASE_URL is required")
	ErrInvalidDatabaseURL = errors.New("invalid database configuration")
	ErrPoolUnavailable    = errors.New("database connection unavailable")
)

// Config holds PostgreSQL pool initialization parameters.
type Config struct {
	DatabaseURL string
	MaxConns    int32
}

// OpenPool parses databaseURL, configures pgxpool limits, and verifies connectivity.
// Returned errors intentionally omit connection string details so DSNs never leak.
func OpenPool(ctx context.Context, databaseURL string, maxConns int32) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, ErrMissingDatabaseURL
	}
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, ErrInvalidDatabaseURL
	}
	if maxConns <= 0 {
		maxConns = defaultMaxConns
	}
	if maxConns < minMaxConns || maxConns > maxMaxConns {
		return nil, ErrInvalidDatabaseURL
	}
	cfg.MaxConns = maxConns
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, ErrPoolUnavailable
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, ErrPoolUnavailable
	}
	return pool, nil
}

// PoolPinger adapts *pgxpool.Pool to healthapp.DBPinger.
type PoolPinger struct {
	Pool *pgxpool.Pool
}

// Ping verifies database reachability within a bounded timeout.
func (p PoolPinger) Ping(ctx context.Context) error {
	if p.Pool == nil {
		return ErrPoolUnavailable
	}
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := p.Pool.Ping(pingCtx); err != nil {
		return ErrPoolUnavailable
	}
	return nil
}
