// Package notifications is the push/local notification service. In
// Phase 1 it is wired but not implemented: Start logs that plainly and
// does nothing else. There is no fake notification delivery here —
// push notifications (reply/mark-read from a notification, grouping by
// chat) are a Phase 2/3 item.
package notifications

import (
	"context"
	"log/slog"
)

// Service is the notification service. It holds no state in Phase 1
// beyond its logger.
type Service struct {
	log *slog.Logger
}

// New returns a Service.
func New(log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{log: log}
}

// Start logs that notifications are not yet implemented in Phase 1
// and does nothing else. It returns nil so bootstrap can wire the
// service without pretending a notification was delivered.
func (s *Service) Start(ctx context.Context) error {
	s.log.Info("notifications service not yet implemented in Phase 1")
	return nil
}

// Stop logs that the service stopped and does nothing else.
func (s *Service) Stop() error {
	s.log.Info("notifications service stopped")
	return nil
}
