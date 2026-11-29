// Package healthapp implements the service health check use case.
package healthapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/shared"
)

// DBPinger abstracts database readiness checks without importing database drivers.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// Service computes health reports using an optional database pinger.
type Service struct {
	version string
	pinger  DBPinger
}

func NewService(version string, pinger DBPinger) *Service {
	if version == "" {
		version = "dev"
	}
	return &Service{version: version, pinger: pinger}
}

func (s *Service) Check(ctx context.Context) shared.HealthReport {
	report := shared.HealthReport{
		Status:  "ok",
		Version: s.version,
		DB:      "unconfigured",
	}
	if s.pinger == nil {
		return report
	}
	if err := s.pinger.Ping(ctx); err != nil {
		report.Status = "degraded"
		report.DB = "unavailable"
		return report
	}
	report.DB = "ok"
	return report
}
