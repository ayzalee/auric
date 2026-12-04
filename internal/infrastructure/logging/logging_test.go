package logging

import "testing"

func TestNewValidLevels(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "error", "DEBUG", "Info"} {
		if _, err := New(level); err != nil {
			t.Errorf("New(%q): %v", level, err)
		}
	}
}

func TestNewBadLevel(t *testing.T) {
	for _, level := range []string{"verbose", "trace", "", "fatal"} {
		if _, err := New(level); err == nil {
			t.Errorf("New(%q) = nil error, want error", level)
		}
	}
}
