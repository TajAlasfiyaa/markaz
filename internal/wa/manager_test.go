package wa

import (
	"testing"
	"time"
)

func TestIsStale(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	window := 30 * time.Minute
	paired := now.Add(-5 * time.Minute)

	cases := []struct {
		name     string
		sent     time.Time
		pairedAt *time.Time
		want     bool
	}{
		{"recent", now.Add(-time.Minute), nil, false},
		{"older than window", now.Add(-31 * time.Minute), nil, true},
		{"after pairing", now.Add(-time.Minute), &paired, false},
		{"before pairing", now.Add(-10 * time.Minute), &paired, true},
	}
	for _, c := range cases {
		if got := isStale(c.sent, now, window, c.pairedAt); got != c.want {
			t.Errorf("%s: isStale = %v, want %v", c.name, got, c.want)
		}
	}
}
