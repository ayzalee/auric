package contacts

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"auric/internal/domain/contact"
)

type fakeStore struct {
	mu       sync.Mutex
	contacts map[string]contact.Contact
}

func (f *fakeStore) SaveContact(_ context.Context, c contact.Contact) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.contacts == nil {
		f.contacts = make(map[string]contact.Contact)
	}
	f.contacts[c.JID] = c
	return nil
}

func (f *fakeStore) GetContact(_ context.Context, jid string) (contact.Contact, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.contacts[jid]
	if !ok {
		return contact.Contact{}, errors.New("not found")
	}
	return c, nil
}

func (f *fakeStore) ListContacts(_ context.Context, limit, offset int) ([]contact.Contact, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []contact.Contact{}
	for _, c := range f.contacts {
		out = append(out, c)
	}
	if offset >= len(out) {
		return []contact.Contact{}, nil
	}
	end := offset + limit
	if limit <= 0 || end > len(out) {
		end = len(out)
	}
	return out[offset:end], nil
}

func TestServiceSaveGetList(t *testing.T) {
	svc := New(&fakeStore{}, slog.Default())
	ctx := context.Background()
	c := contact.Contact{JID: "123@s.whatsapp.net", PushName: "Ada", FullName: "Ada Lovelace"}
	if err := svc.Save(ctx, c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := svc.Get(ctx, "123@s.whatsapp.net")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.FullName != "Ada Lovelace" || got.PushName != "Ada" {
		t.Fatalf("Get = %+v", got)
	}
	list, err := svc.List(ctx, 10, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List len = %d, want 1", len(list))
	}
}

func TestServiceValidation(t *testing.T) {
	svc := New(&fakeStore{}, slog.Default())
	ctx := context.Background()
	if err := svc.Save(ctx, contact.Contact{}); err == nil {
		t.Fatal("Save without JID must fail")
	}
	if _, err := svc.Get(ctx, ""); err == nil {
		t.Fatal("Get without JID must fail")
	}
	if _, err := svc.Get(ctx, "missing@s.whatsapp.net"); err == nil {
		t.Fatal("Get of an unknown contact must fail")
	}
}
