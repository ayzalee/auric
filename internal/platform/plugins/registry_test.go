package plugins

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"testing"
)

type fakePlugin struct {
	name       string
	started    bool
	stopped    bool
	startErr   error
	stopErr    error
	startOrder *[]string
	stopOrder  *[]string
}

func (f *fakePlugin) Name() string { return f.name }
func (f *fakePlugin) Start(ctx context.Context) error {
	f.started = true
	if f.startOrder != nil {
		*f.startOrder = append(*f.startOrder, f.name)
	}
	return f.startErr
}
func (f *fakePlugin) Stop() error {
	f.stopped = true
	if f.stopOrder != nil {
		*f.stopOrder = append(*f.stopOrder, f.name)
	}
	return f.stopErr
}

func TestRegistryLifecycleOrder(t *testing.T) {
	r := New(slog.Default())
	var starts, stops []string
	a := &fakePlugin{name: "a", startOrder: &starts, stopOrder: &stops}
	b := &fakePlugin{name: "b", startOrder: &starts, stopOrder: &stops}
	if err := r.Register("a", a); err != nil {
		t.Fatalf("Register a: %v", err)
	}
	if err := r.Register("b", b); err != nil {
		t.Fatalf("Register b: %v", err)
	}
	if got := r.Names(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("Names = %v, want [a b]", got)
	}
	if err := r.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !reflect.DeepEqual(starts, []string{"a", "b"}) {
		t.Fatalf("start order = %v, want [a b]", starts)
	}
	if err := r.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	// Stop runs in reverse registration order.
	if !reflect.DeepEqual(stops, []string{"b", "a"}) {
		t.Fatalf("stop order = %v, want [b a]", stops)
	}
	if !a.stopped || !b.stopped {
		t.Fatal("both plugins must be stopped")
	}
	// Second Stop is a no-op.
	if err := r.Stop(); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
}

func TestRegistryValidation(t *testing.T) {
	r := New(slog.Default())
	if err := r.Register("", &fakePlugin{name: ""}); err == nil {
		t.Fatal("empty name must be rejected")
	}
	if err := r.Register("x", nil); err == nil {
		t.Fatal("nil plugin must be rejected")
	}
	if err := r.Register("x", &fakePlugin{name: "x"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := r.Register("x", &fakePlugin{name: "x"}); err == nil {
		t.Fatal("duplicate name must be rejected")
	}
}

func TestRegistryStartError(t *testing.T) {
	r := New(slog.Default())
	bad := &fakePlugin{name: "bad", startErr: errors.New("nope")}
	if err := r.Register("bad", bad); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := r.Start(context.Background()); err == nil {
		t.Fatal("Start must return the plugin error")
	}
}

func TestRegistryStopErrorJoined(t *testing.T) {
	r := New(slog.Default())
	a := &fakePlugin{name: "a", stopErr: errors.New("a failed")}
	b := &fakePlugin{name: "b", stopErr: errors.New("b failed")}
	_ = r.Register("a", a)
	_ = r.Register("b", b)
	if err := r.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := r.Stop(); err == nil {
		t.Fatal("Stop must return joined errors")
	} else if !errors.Is(err, a.stopErr) && !errors.Is(err, b.stopErr) {
		t.Fatalf("joined error %v must contain a plugin error", err)
	}
	if !a.stopped || !b.stopped {
		t.Fatal("both plugins must be stopped even when one errors")
	}
}

func TestRegistryEmpty(t *testing.T) {
	r := New(slog.Default())
	if err := r.Start(context.Background()); err != nil {
		t.Fatalf("empty Start: %v", err)
	}
	if err := r.Stop(); err != nil {
		t.Fatalf("empty Stop: %v", err)
	}
}
