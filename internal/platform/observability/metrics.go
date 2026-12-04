// Package observability holds the application's counters. Metrics are
// plain-text, not Prometheus format: GET /metrics renders one
// "name value" line per counter (see Metrics.WritePlainText). Counters
// are atomic so event handlers, the HTTP server and the scheduler can
// increment them concurrently without a lock.
package observability

import (
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
)

// Metric names, rendered verbatim on /metrics.
const (
	MetricMessagesReceived = "messages_received"
	MetricMessagesSent     = "messages_sent"
	MetricEventsProcessed  = "events_processed"
	MetricEventsFailed     = "events_failed"
	MetricReconnects       = "reconnects"
)

// Metrics holds the application's counters.
type Metrics struct {
	messagesReceived atomic.Uint64
	messagesSent     atomic.Uint64
	eventsProcessed  atomic.Uint64
	eventsFailed     atomic.Uint64
	reconnects       atomic.Uint64
}

// New returns a Metrics with all counters at zero.
func New() *Metrics { return &Metrics{} }

// IncMessagesReceived records one inbound message.
func (m *Metrics) IncMessagesReceived() { m.messagesReceived.Add(1) }

// IncMessagesSent records one outbound message.
func (m *Metrics) IncMessagesSent() { m.messagesSent.Add(1) }

// IncEventsProcessed records one event handled without error.
func (m *Metrics) IncEventsProcessed() { m.eventsProcessed.Add(1) }

// IncEventsFailed records one event that failed to be handled.
func (m *Metrics) IncEventsFailed() { m.eventsFailed.Add(1) }

// IncReconnects records one reconnection.
func (m *Metrics) IncReconnects() { m.reconnects.Add(1) }

// Counts returns a snapshot of every counter by name.
func (m *Metrics) Counts() map[string]uint64 {
	return map[string]uint64{
		MetricMessagesReceived: m.messagesReceived.Load(),
		MetricMessagesSent:     m.messagesSent.Load(),
		MetricEventsProcessed:  m.eventsProcessed.Load(),
		MetricEventsFailed:     m.eventsFailed.Load(),
		MetricReconnects:       m.reconnects.Load(),
	}
}

// WritePlainText renders the counters as "name value" lines, one per
// counter, in a stable order. This is deliberately plain text, not
// Prometheus exposition format.
func (m *Metrics) WritePlainText(w io.Writer) error {
	for _, line := range []string{
		fmt.Sprintf("%s %d\n", MetricMessagesReceived, m.messagesReceived.Load()),
		fmt.Sprintf("%s %d\n", MetricMessagesSent, m.messagesSent.Load()),
		fmt.Sprintf("%s %d\n", MetricEventsProcessed, m.eventsProcessed.Load()),
		fmt.Sprintf("%s %d\n", MetricEventsFailed, m.eventsFailed.Load()),
		fmt.Sprintf("%s %d\n", MetricReconnects, m.reconnects.Load()),
	} {
		if _, err := io.WriteString(w, line); err != nil {
			return err
		}
	}
	return nil
}

// ServeHTTP renders GET /metrics as plain text. Other methods get 405.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err := m.WritePlainText(w); err != nil {
		// The header is already sent; there is nothing useful left to
		// do except record that the write failed. Callers see a
		// truncated body, which is a client-disconnect in practice.
		return
	}
}
