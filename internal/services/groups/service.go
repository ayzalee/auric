// Package groups is the group service: List/Get/Save backed by the
// database Store. Group records arrive from engine events (group info
// updates, joins) and history sync.
package groups

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"auric/internal/domain/group"
)

// Store is the subset of the database Store this service needs. The
// concrete *database.Store implements it; tests use a fake.
type Store interface {
	SaveGroup(ctx context.Context, g group.Group) error
	GetGroup(ctx context.Context, jid string) (group.Group, error)
	ListGroups(ctx context.Context, limit, offset int) ([]group.Group, error)
}

// Service persists and reads groups.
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

// List returns groups ordered by JID, paginated. limit <= 0 means the
// store default (50); limit is capped by the store.
func (s *Service) List(ctx context.Context, limit, offset int) ([]group.Group, error) {
	groups, err := s.store.ListGroups(ctx, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("groups: List: %w", err)
	}
	return groups, nil
}

// Get returns the group for jid, with its participants, or an error
// when it is not stored.
func (s *Service) Get(ctx context.Context, jid string) (group.Group, error) {
	if strings.TrimSpace(jid) == "" {
		return group.Group{}, fmt.Errorf("groups: Get requires a JID")
	}
	g, err := s.store.GetGroup(ctx, jid)
	if err != nil {
		return group.Group{}, fmt.Errorf("groups: Get %s: %w", jid, err)
	}
	return g, nil
}

// Save inserts or updates a group and its participant list.
func (s *Service) Save(ctx context.Context, g group.Group) error {
	if strings.TrimSpace(g.JID) == "" {
		return fmt.Errorf("groups: Save requires a JID")
	}
	if err := s.store.SaveGroup(ctx, g); err != nil {
		return fmt.Errorf("groups: Save %s: %w", g.JID, err)
	}
	s.log.Debug("group saved", "jid", g.JID, "participants", len(g.Participants))
	return nil
}
