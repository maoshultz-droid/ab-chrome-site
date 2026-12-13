package browser

import (
	"context"
	"errors"
	"math/bits"
	"sync"
	"time"

	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
)

// Nanoseconds, exact below 64 ns, then 32 buckets per doubling.
// Report the upper bound (less than 3.125% rounding error).
type histogram struct {
	bins [59 * 32]uint64
	n    uint64
}

func (h *histogram) add(d time.Duration) {
	ns := uint64(max(0, d))
	shift := max(0, bits.Len64(ns)-6)
	h.bins[shift*32+int(ns>>shift)]++
	h.n++
}

func (h *histogram) percentileMS(percent uint64) float64 {
	if h.n == 0 {
		return 0
	}
	rank := (h.n*percent + 99) / 100
	for i, n := range h.bins {
		if rank > n {
			rank -= n
			continue
		}
		shift := max(0, i/32-1)
		upper := (uint64(i-shift*32+1) << shift) - 1
		return float64(upper) / float64(time.Millisecond)
	}
	return 0
}

type timings struct{ total, queue, rules histogram }

func (t *timings) summary() desktop.LatencySummary {
	summarize := func(h *histogram) desktop.Distribution {
		return desktop.Distribution{MedianMS: h.percentileMS(50), P95MS: h.percentileMS(95)}
	}
	return desktop.LatencySummary{Samples: t.total.n, Total: summarize(&t.total), Queue: summarize(&t.queue), Rules: summarize(&t.rules)}
}

// One collector per statistics-enabled browser session. Never store request data.
type latencyStats struct {
	mu               sync.Mutex
	stopped          bool
	allowed, blocked timings
	errors, timeouts uint64
}

type decision struct {
	block        bool
	queue, rules time.Duration
	err          error
}

func (s *latencyStats) record(d decision, total time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	if errors.Is(d.err, context.DeadlineExceeded) {
		s.timeouts++
		return
	}
	if d.err != nil {
		s.errors++
		return
	}
	t := &s.allowed
	if d.block {
		t = &s.blocked
	}
	t.total.add(total)
	t.queue.add(d.queue)
	t.rules.add(d.rules)
}
func (s *latencyStats) snapshot() desktop.Latency {
	if s == nil {
		return desktop.Latency{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return desktop.Latency{Allowed: s.allowed.summary(), Blocked: s.blocked.summary(), Errors: s.errors, Timeouts: s.timeouts}
}
func (s *latencyStats) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	s.allowed, s.blocked = timings{}, timings{}
	s.errors, s.timeouts = 0, 0
}
