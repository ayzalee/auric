// Package contacts is the contact service: List/Get/Save backed by
// the database Store. Contacts arrive from engine events and history
// sync; this service is the single place that persists and reads them.
package contacts

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"auric/internal/domain/contact"
)

// Store is the subset of the database Store this service needs. The
// concrete *database.Store implements it; tests use a fake.
type Store interface {
	SaveContact(ctx context.Context, c contact.Contact) error
	GetContact(ctx context.Context, jid string) (contact.Contact, error)
	ListContacts(ctx context.Context, limit, offset int) ([]contact.Contact, error)
}

// Service persists and reads contacts.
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

// List returns contacts ordered by JID, paginated. limit <= 0 means the
// store default (50); limit is capped by the store.
func (s *Service) List(ctx context.Context, limit, offset int) ([]contact.Contact, error) {
	contacts, err := s.store.ListContacts(ctx, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("contacts: List: %w", err)
	}
	return contacts, nil
}

// Get returns the contact for jid, or an error when it is not stored.
func (s *Service) Get(ctx context.Context, jid string) (contact.Contact, error) {
	if strings.TrimSpace(jid) == "" {
		return contact.Contact{}, fmt.Errorf("contacts: Get requires a JID")
	}
	c, err := s.store.GetContact(ctx, jid)
	if err != nil {
		return contact.Contact{}, fmt.Errorf("contacts: Get %s: %w", jid, err)
	}
	return c, nil
}

// Save inserts or updates a contact.
func (s *Service) Save(ctx context.Context, c contact.Contact) error {
	if strings.TrimSpace(c.JID) == "" {
		return fmt.Errorf("contacts: Save requires a JID")
	}
	if err := s.store.SaveContact(ctx, c); err != nil {
		return fmt.Errorf("contacts: Save %s: %w", c.JID, err)
	}
	s.log.Debug("contact saved", "jid", c.JID)
	return nil
}
