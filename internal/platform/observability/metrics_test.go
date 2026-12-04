package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestMetricsCountsAndPlainText(t *testing.T) {
	m := New()
	m.IncMessagesReceived()
	m.IncMessagesReceived()
	m.IncMessagesSent()
	m.IncEventsProcessed()
	m.IncEventsFailed()
	m.IncReconnects()

	counts := m.Counts()
	if counts[MetricMessagesReceived] != 2 || counts[MetricMessagesSent] != 1 ||
		counts[MetricEventsProcessed] != 1 || counts[MetricEventsFailed] != 1 ||
		counts[MetricReconnects] != 1 {
		t.Fatalf("unexpected counts: %v", counts)
	}

	var sb strings.Builder
	if err := m.WritePlainText(&sb); err != nil {
		t.Fatalf("WritePlainText: %v", err)
	}
	want := "messages_received 2\nmessages_sent 1\nevents_processed 1\nevents_failed 1\nreconnects 1\n"
	if sb.String() != want {
		t.Fatalf("plain text:\n%s\nwant:\n%s", sb.String(), want)
	}
	// Plain text, not Prometheus: no HELP/TYPE lines, no labels.
	if strings.Contains(sb.String(), "#") || strings.Contains(sb.String(), "{") {
		t.Fatalf("output must be plain 'name value' lines, got:\n%s", sb.String())
	}
}

func TestMetricsConcurrent(t *testing.T) {
	m := New()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				m.IncMessagesReceived()
			}
		}()
	}
	wg.Wait()
	if got := m.Counts()[MetricMessagesReceived]; got != 5000 {
		t.Fatalf("got %d, want 5000", got)
	}
}

func TestMetricsHandler(t *testing.T) {
	m := New()
	m.IncMessagesSent()
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("content-type = %q, want text/plain", ct)
	}
	if !strings.Contains(rec.Body.String(), "messages_sent 1\n") {
		t.Fatalf("body = %q", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/metrics", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", rec.Code)
	}
}
