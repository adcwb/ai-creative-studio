package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestOpenPoolValidationAndRedaction(t *testing.T) {
	ctx := context.Background()

	if _, err := OpenPool(ctx, "", 16); !errors.Is(err, ErrMissingDatabaseURL) {
		t.Fatalf("expected ErrMissingDatabaseURL, got %v", err)
	}

	secretDSN := "postgres://studio:SUPER-SECRET-PASSWORD@127.0.0.1:invalid/studio"
	_, err := OpenPool(ctx, secretDSN, 16)
	if !errors.Is(err, ErrInvalidDatabaseURL) {
		t.Fatalf("expected ErrInvalidDatabaseURL, got %v", err)
	}
	if strings.Contains(err.Error(), "SUPER-SECRET-PASSWORD") {
		t.Fatal("error leaked DSN password")
	}

	_, err = OpenPool(ctx, "postgres://studio:pass@127.0.0.1:5432/studio", 999)
	if !errors.Is(err, ErrInvalidDatabaseURL) {
		t.Fatalf("expected ErrInvalidDatabaseURL for out-of-range maxConns, got %v", err)
	}

	if err := (PoolPinger{}).Ping(ctx); !errors.Is(err, ErrPoolUnavailable) {
		t.Fatalf("nil PoolPinger should return ErrPoolUnavailable, got %v", err)
	}
}
