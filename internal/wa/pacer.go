package wa

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"
	"unicode/utf8"
)

// Pacer spaces out one number's outgoing messages: a random gap between
// consecutive sends, and no more than maxPerMinute in any minute.
type Pacer struct {
	minGap, maxGap time.Duration
	maxPerMinute   int

	now   func() time.Time
	rnd   func() float64
	sleep func(context.Context, time.Duration) error

	mu     sync.Mutex
	last   time.Time
	recent []time.Time // send times within the last minute, oldest first
}

// NewPacer returns a Pacer using the real clock.
func NewPacer(minGap, maxGap time.Duration, maxPerMinute int) *Pacer {
	return &Pacer{
		minGap:       minGap,
		maxGap:       maxGap,
		maxPerMinute: maxPerMinute,
		now:          time.Now,
		rnd:          rand.Float64,
		sleep:        sleepCtx,
	}
}

// Wait blocks until the next message may be sent.
func (p *Pacer) Wait(ctx context.Context) error {
	return p.sleep(ctx, p.reserve())
}

// reserve books the next send slot and returns how long to wait for it.
func (p *Pacer) reserve() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := p.now()
	gap := p.minGap + time.Duration(p.rnd()*float64(p.maxGap-p.minGap))
	next := now
	if !p.last.IsZero() && p.last.Add(gap).After(next) {
		next = p.last.Add(gap)
	}
	for {
		for len(p.recent) > 0 && !p.recent[0].After(next.Add(-time.Minute)) {
			p.recent = p.recent[1:]
		}
		if len(p.recent) < p.maxPerMinute {
			break
		}
		next = p.recent[0].Add(time.Minute)
	}
	p.recent = append(p.recent, next)
	p.last = next
	return next.Sub(now)
}

// TypingDuration is how long to show "typing…" before sending text.
func TypingDuration(text string) time.Duration {
	d := 800*time.Millisecond + time.Duration(utf8.RuneCountInString(text))*30*time.Millisecond
	return min(max(d, time.Second), 5*time.Second)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
