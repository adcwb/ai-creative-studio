package healthapp

import (
	"context"
	"errors"
	"testing"
)

type stubPinger struct {
	err error
}

func (p stubPinger) Ping(context.Context) error {
	return p.err
}

func TestHealthServiceCheck(t *testing.T) {
	ctx := context.Background()

	unconfigured := NewService("", nil).Check(ctx)
	if unconfigured.Status != "ok" || unconfigured.Version != "dev" || unconfigured.DB != "unconfigured" {
		t.Fatalf("unexpected unconfigured report: %+v", unconfigured)
	}

	healthy := NewService("v2.0.0", stubPinger{}).Check(ctx)
	if healthy.Status != "ok" || healthy.Version != "v2.0.0" || healthy.DB != "ok" {
		t.Fatalf("unexpected healthy report: %+v", healthy)
	}

	degraded := NewService("v2.0.0", stubPinger{err: errors.New("connection refused")}).Check(ctx)
	if degraded.Status != "degraded" || degraded.DB != "unavailable" {
		t.Fatalf("unexpected degraded report: %+v", degraded)
	}
}
