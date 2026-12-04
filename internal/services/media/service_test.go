package media

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"auric/internal/domain/media"
)

type fakeStore struct {
	mu    sync.Mutex
	media map[string]media.Media
}

func (f *fakeStore) SaveMedia(_ context.Context, m media.Media) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.media == nil {
		f.media = make(map[string]media.Media)
	}
	if m.ID == "" {
		m.ID = "generated-id"
	}
	f.media[m.ID] = m
	return nil
}

func (f *fakeStore) GetMedia(_ context.Context, id string) (media.Media, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.media[id]
	if !ok {
		return media.Media{}, errors.New("not found")
	}
	return m, nil
}

func TestServiceSaveGetMedia(t *testing.T) {
	svc := New(&fakeStore{}, slog.Default())
	ctx := context.Background()
	m := media.Media{
		ID:        "m1",
		MessageID: "chat:proto1",
		Kind:      "image",
		MIMEType:  "image/jpeg",
		URL:       "https://example.invalid/media/1",
		Size:      12345,
	}
	if err := svc.SaveMedia(ctx, m); err != nil {
		t.Fatalf("SaveMedia: %v", err)
	}
	got, err := svc.GetMedia(ctx, "m1")
	if err != nil {
		t.Fatalf("GetMedia: %v", err)
	}
	if got.URL != m.URL || got.Size != 12345 || got.Kind != "image" {
		t.Fatalf("GetMedia = %+v", got)
	}
}

func TestServiceValidation(t *testing.T) {
	svc := New(&fakeStore{}, slog.Default())
	ctx := context.Background()
	if err := svc.SaveMedia(ctx, media.Media{ID: "x"}); err == nil {
		t.Fatal("SaveMedia without MessageID must fail")
	}
	if _, err := svc.GetMedia(ctx, ""); err == nil {
		t.Fatal("GetMedia without ID must fail")
	}
	if _, err := svc.GetMedia(ctx, "missing"); err == nil {
		t.Fatal("GetMedia of unknown media must fail")
	}
}
