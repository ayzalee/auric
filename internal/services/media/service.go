// Package media is the media service: metadata persistence only
// (SaveMedia/GetMedia) backed by the database Store.
//
// Media download is NOT implemented in Phase 1. There is deliberately
// no Download method here: the Engine interface has no download method
// in Phase 1, and a stub that pretended to download would be a fake
// implementation. Downloading (fetch, decrypt, verify, store to disk)
// is a Phase 2 item; until then only the metadata the adapter reports
// (URL, direct path, hashes, size) is persisted.
package media

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"auric/internal/domain/media"
)

// Store is the subset of the database Store this service needs. The
// concrete *database.Store implements it; tests use a fake.
type Store interface {
	SaveMedia(ctx context.Context, m media.Media) error
	GetMedia(ctx context.Context, id string) (media.Media, error)
}

// Service persists and reads media metadata.
type Service struct {
	store Store
	log   *slog.Logger
}

// New returns a Service backed by store.
func New(store Store, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{store: store, log: log}
}

// SaveMedia inserts or replaces the metadata record for one media
// attachment. It never downloads anything and never stores a media
// key: MediaKey is not a column in the app DB by design.
func (s *Service) SaveMedia(ctx context.Context, m media.Media) error {
	if strings.TrimSpace(m.MessageID) == "" {
		return fmt.Errorf("media: SaveMedia requires a MessageID")
	}
	if err := s.store.SaveMedia(ctx, m); err != nil {
		return fmt.Errorf("media: SaveMedia %s: %w", m.ID, err)
	}
	s.log.Debug("media metadata saved", "id", m.ID, "message_id", m.MessageID, "kind", m.Kind)
	return nil
}

// GetMedia returns the metadata record for id, or an error when it is
// not stored.
func (s *Service) GetMedia(ctx context.Context, id string) (media.Media, error) {
	if strings.TrimSpace(id) == "" {
		return media.Media{}, fmt.Errorf("media: GetMedia requires an ID")
	}
	m, err := s.store.GetMedia(ctx, id)
	if err != nil {
		return media.Media{}, fmt.Errorf("media: GetMedia %s: %w", id, err)
	}
	return m, nil
}
