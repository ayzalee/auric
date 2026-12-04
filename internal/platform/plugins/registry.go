// Package plugins is the plugin registry. A Plugin is a named,
// startable/stoppable component. No plugins ship in Phase 1: the
// registry exists so later phases (and out-of-tree plugins) have a
// single wiring point, and so bootstrap can start/stop the plugin
// lifecycle even while the registry is empty.
package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
)

// Plugin is the interface every plugin implements.
type Plugin interface {
	// Name returns the plugin's unique name.
	Name() string
	// Start starts the plugin. It is called once, in registration order.
	Start(ctx context.Context) error
	// Stop stops the plugin. It is called in reverse registration
	// order during shutdown.
	Stop() error
}

// Registry holds registered plugins and drives their lifecycle.
type Registry struct {
	log *slog.Logger

	mu      sync.Mutex
	plugins []Plugin
	byName  map[string]struct{}
	started bool
}

// New returns an empty Registry.
func New(log *slog.Logger) *Registry {
	if log == nil {
		log = slog.Default()
	}
	return &Registry{log: log, byName: make(map[string]struct{})}
}

// Register adds a plugin. Empty names, nil plugins and duplicate names
// are rejected. Plugins must be registered before Start.
func (r *Registry) Register(name string, p Plugin) error {
	if name == "" {
		return fmt.Errorf("plugins: name must not be empty")
	}
	if p == nil {
		return fmt.Errorf("plugins: plugin %q is nil", name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started {
		return fmt.Errorf("plugins: cannot register %q after Start", name)
	}
	if _, ok := r.byName[name]; ok {
		return fmt.Errorf("plugins: plugin %q already registered", name)
	}
	r.plugins = append(r.plugins, p)
	r.byName[name] = struct{}{}
	r.log.Info("plugin registered", "plugin", name)
	return nil
}

// Names returns the registered plugin names in registration order.
func (r *Registry) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.plugins))
	for _, p := range r.plugins {
		out = append(out, p.Name())
	}
	return out
}

// Start starts every registered plugin in registration order. With no
// plugins registered it is a no-op returning nil. If a plugin fails to
// start, the error is returned; plugins started before it keep running.
func (r *Registry) Start(ctx context.Context) error {
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return fmt.Errorf("plugins: already started")
	}
	r.started = true
	plugins := append([]Plugin(nil), r.plugins...)
	r.mu.Unlock()

	for _, p := range plugins {
		if err := p.Start(ctx); err != nil {
			return fmt.Errorf("plugins: start %q: %w", p.Name(), err)
		}
		r.log.Info("plugin started", "plugin", p.Name())
	}
	return nil
}

// Stop stops every registered plugin in reverse registration order.
// Errors from multiple plugins are joined. It is safe to call Stop
// before Start or more than once.
func (r *Registry) Stop() error {
	r.mu.Lock()
	if !r.started {
		r.mu.Unlock()
		return nil
	}
	r.started = false
	plugins := append([]Plugin(nil), r.plugins...)
	r.mu.Unlock()

	var errs []error
	for i := len(plugins) - 1; i >= 0; i-- {
		p := plugins[i]
		if err := p.Stop(); err != nil {
			errs = append(errs, fmt.Errorf("plugins: stop %q: %w", p.Name(), err))
			continue
		}
		r.log.Info("plugin stopped", "plugin", p.Name())
	}
	return errors.Join(errs...)
}
