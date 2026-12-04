package synchronization

import (
	"context"
	"log/slog"
	"testing"
)

func TestServiceStartStopAreNoOps(t *testing.T) {
	s := New(slog.Default())
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}
