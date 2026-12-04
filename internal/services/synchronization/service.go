// Package synchronization is the history-sync service. In Phase 1 it
// is wired but not implemented: Start logs that plainly and does
// nothing else. There is no fake "sync" here — history sync (pulling
// past messages/contacts from the phone, tracking sync progress) is a
// Phase 2 item, driven by the engine's history-sync events.
package synchronization

import (
	"context"
	"log/slog"
)

// Service is the history-sync service. It holds no state in Phase 1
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

// Start logs that synchronization is not yet implemented in Phase 1
// and does nothing else. It returns nil so bootstrap can wire the
// service without pretending a sync ran.
func (s *Service) Start(ctx context.Context) error {
	s.log.Info("synchronization service not yet implemented in Phase 1")
	return nil
}

// Stop logs that the service stopped and does nothing else.
func (s *Service) Stop() error {
	s.log.Info("synchronization service stopped")
	return nil
}
