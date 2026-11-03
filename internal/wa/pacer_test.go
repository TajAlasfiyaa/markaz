package wa

import (
	"strings"
	"testing"
	"time"
)

// fakePacer returns a Pacer on a manual clock that advances by each wait.
func fakePacer(minGap, maxGap time.Duration, perMinute int, rnd float64) (*Pacer, *time.Time) {
	clock := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	p := NewPacer(minGap, maxGap, perMinute)
	p.now = func() time.Time { return clock }
	p.rnd = func() float64 { return rnd }
	return p, &clock
}

func TestPacerGap(t *testing.T) {
	p, clock := fakePacer(2*time.Second, 4*time.Second, 100, 0.5)

	if d := p.reserve(); d != 0 {
		t.Fatalf("first send waited %v", d)
	}
	if d := p.reserve(); d != 3*time.Second {
		t.Fatalf("second send waited %v, want 3s", d)
	}
	*clock = clock.Add(10 * time.Second)
	if d := p.reserve(); d != 0 {
		t.Fatalf("send after a pause waited %v", d)
	}
}

func TestPacerPerMinuteCap(t *testing.T) {
	p, clock := fakePacer(0, 0, 3, 0)
	start := *clock
	for i := range 3 {
		if d := p.reserve(); d != 0 {
			t.Fatalf("send %d waited %v", i, d)
		}
	}
	if d := p.reserve(); d != time.Minute {
		t.Fatalf("fourth send waited %v, want 1m", d)
	}
	*clock = start.Add(time.Minute)
	if d := p.reserve(); d != 0 {
		t.Fatalf("fifth send at +1m waited %v, want 0 (slot already freed)", d)
	}
}

func TestTypingDuration(t *testing.T) {
	if d := TypingDuration(""); d != time.Second {
		t.Errorf("empty text: %v", d)
	}
	if d := TypingDuration(strings.Repeat("س", 1000)); d != 5*time.Second {
		t.Errorf("long text: %v", d)
	}
	if d := TypingDuration(strings.Repeat("a", 50)); d != 2300*time.Millisecond {
		t.Errorf("50 runes: %v", d)
	}
}
