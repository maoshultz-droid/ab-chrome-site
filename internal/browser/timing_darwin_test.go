//go:build integration

package browser

import (
	"github.com/AdguardTeam/urlfilter/rules"
	"sync/atomic"
	"syscall"
	"time"
)

type measuredMatcher struct {
	matcher
	count, nanos atomic.Int64
}

func (m *measuredMatcher) Blocked(url, origin string, kind rules.RequestType) bool {
	start := time.Now()
	blocked := m.matcher.Blocked(url, origin, kind)
	m.nanos.Add(time.Since(start).Nanoseconds())
	m.count.Add(1)
	return blocked
}
func init() {
	kitMatcher = func(m matcher, result map[string]any) matcher {
		meter := &measuredMatcher{matcher: m}
		kitFinish = func() {
			if n := meter.count.Load(); n > 0 {
				result["mean_rule_us"] = float64(meter.nanos.Load()) / float64(n) / 1000
			}
		}
		return meter
	}
	kitSample = func() (time.Duration, int64) {
		var r syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
			panic(err)
		}
		return time.Duration(r.Utime.Nano() + r.Stime.Nano()), r.Maxrss
	}
}
