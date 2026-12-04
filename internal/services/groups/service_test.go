package groups

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"auric/internal/domain/group"
)

type fakeStore struct {
	mu     sync.Mutex
	groups map[string]group.Group
}

func (f *fakeStore) SaveGroup(_ context.Context, g group.Group) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.groups == nil {
		f.groups = make(map[string]group.Group)
	}
	f.groups[g.JID] = g
	return nil
}

func (f *fakeStore) GetGroup(_ context.Context, jid string) (group.Group, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.groups[jid]
	if !ok {
		return group.Group{}, errors.New("not found")
	}
	return g, nil
}

func (f *fakeStore) ListGroups(_ context.Context, limit, offset int) ([]group.Group, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []group.Group{}
	for _, g := range f.groups {
		out = append(out, g)
	}
	if offset >= len(out) {
		return []group.Group{}, nil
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
	g := group.Group{
		JID:          "123@g.us",
		Name:         "Friends",
		Participants: []string{"111@s.whatsapp.net", "222@s.whatsapp.net"},
	}
	if err := svc.Save(ctx, g); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := svc.Get(ctx, "123@g.us")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Friends" || len(got.Participants) != 2 {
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
	if err := svc.Save(ctx, group.Group{}); err == nil {
		t.Fatal("Save without JID must fail")
	}
	if _, err := svc.Get(ctx, ""); err == nil {
		t.Fatal("Get without JID must fail")
	}
	if _, err := svc.Get(ctx, "missing@g.us"); err == nil {
		t.Fatal("Get of an unknown group must fail")
	}
}
