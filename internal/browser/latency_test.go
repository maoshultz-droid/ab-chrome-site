package browser

import (
	"context"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
)

func TestLatencyDistribution(t *testing.T) {
	var s latencyStats
	for i := 1; i <= 100; i++ {
		s.record(decision{queue: 10 * time.Nanosecond, rules: 20 * time.Nanosecond}, time.Duration(i)*time.Microsecond)
	}
	s.record(decision{block: true}, time.Second)
	v := s.snapshot()
	a := v.Allowed
	if a.Samples != 100 || a.Total.MedianMS < .05 || a.Total.MedianMS > .051563 || a.Total.P95MS < .095 || a.Total.P95MS > .098 || a.Queue.MedianMS != .00001 || a.Rules.P95MS != .00002 || v.Blocked.Samples != 1 || v.Blocked.Total.P95MS < 1000 {
		t.Fatal(v)
	}
	for i := 0; i < 63; i++ {
		var h histogram
		n := time.Duration(1) << i
		h.add(n)
		got := h.percentileMS(95)
		if got < float64(n)/1e6 || got > float64(n)*1.03125/1e6 {
			t.Fatal(i, got)
		}
	}
}

func TestLatencyConcurrency(t *testing.T) {
	var s latencyStats
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				s.record(decision{}, time.Millisecond)
			}
			_ = s.snapshot()
		})
	}
	wg.Wait()
	if s.snapshot().Allowed.Samples != 800 {
		t.Fatal("lost samples")
	}
	s.stop()
	s.record(decision{}, time.Second)
	if s.snapshot() != (desktop.Latency{}) {
		t.Fatal("late sample after reset")
	}
}

type testSession struct {
	cdp.Session
	calls int
	fail  bool
}

func (s *testSession) Call(_ context.Context, method string, _, _ any) error {
	s.calls++
	if s.fail && method == "Fetch.failRequest" {
		return context.DeadlineExceeded
	}
	return nil
}

type blockAll struct{}

func (blockAll) Blocked(string, string, rules.RequestType) bool { return true }

func TestLatencyRecovery(t *testing.T) {
	p := protection{engine: blockAll{}, slots: make(chan struct{}, 1), latency: new(latencyStats)}
	e := &fetch.EventRequestPaused{Request: &network.Request{}}
	b := &testSession{fail: true}
	p.handle(t.Context(), b, e, time.Now())
	if b.calls != 2 || p.latency.snapshot() != (desktop.Latency{Timeouts: 1}) || p.allowed.Load() != 1 {
		t.Fatal(b.calls, p.latency.snapshot())
	}
	p.latency = nil
	b.fail = false
	p.handle(t.Context(), b, e, time.Time{})
	if b.calls != 3 || p.blocked.Load() != 0 || p.latency.snapshot() != (desktop.Latency{}) {
		t.Fatal("statistics disabled")
	}
}

func BenchmarkLatency(b *testing.B) {
	for _, name := range []string{"disabled", "enabled"} {
		b.Run(name, func(b *testing.B) {
			p := protection{engine: blockAll{}, slots: make(chan struct{}, 1)}
			if name == "enabled" {
				p.latency = new(latencyStats)
			}
			e := &fetch.EventRequestPaused{Request: &network.Request{}}
			client := new(testSession)
			b.ReportAllocs()
			for b.Loop() {
				var start time.Time
				if p.latency != nil {
					start = time.Now()
				}
				p.handle(b.Context(), client, e, start)
			}
		})
	}
}

type slowBlock struct{}

func (slowBlock) Blocked(string, string, rules.RequestType) bool {
	time.Sleep(time.Second)
	return true
}

func TestTimeoutOwnsOnlyReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := protection{engine: slowBlock{}, slots: make(chan struct{}, 1), latency: new(latencyStats)}
		first, second := new(testSession), new(testSession)
		e := &fetch.EventRequestPaused{Request: &network.Request{}}
		go p.handle(t.Context(), first, e, time.Now())
		synctest.Wait()
		go p.handle(t.Context(), second, e, time.Now())
		time.Sleep(251 * time.Millisecond)
		synctest.Wait()
		if first.calls != 1 || second.calls != 1 || len(p.slots) != 1 {
			t.Fatal("expected timeout for both waiting and running matcher")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if first.calls != 1 || second.calls != 1 || p.blocked.Load() != 0 || p.allowed.Load() != 2 || p.latency.snapshot().Timeouts != 2 || len(p.slots) != 0 {
			t.Fatal("late matcher must release slot without sending another reply")
		}
	})
}
