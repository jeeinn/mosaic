package system

import (
	"context"

	"mosaic/application/ports"
	"mosaic/domain/tenancy"
)

// InfoDTO is a framework-agnostic view of runtime status.
type InfoDTO struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Milestone string `json:"milestone"`
	RequestID string `json:"request_id"`
	Timestamp string `json:"timestamp"`
}

type Service struct {
	clock ports.Clock
}

func NewService(clock ports.Clock) *Service {
	return &Service{clock: clock}
}

func (s *Service) Info(ctx context.Context) InfoDTO {
	return InfoDTO{
		Name:      "Mosaic",
		Version:   "0.2.0-m0",
		Milestone: "M0",
		RequestID: tenancy.RequestIDFromContext(ctx),
		Timestamp: s.clock.NowUTC().Format("2006-01-02T15:04:05.000Z"),
	}
}
