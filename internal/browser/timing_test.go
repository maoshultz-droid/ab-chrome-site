//go:build integration

package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
)

var kitSample func() (time.Duration, int64)
var kitMatcher func(matcher, map[string]any) matcher
var kitFinish func()

type passThrough struct{}

func (passThrough) Blocked(string, string, rules.RequestType) bool { return false }

// Run one isolated browser per measurement block. scripts/performance.py
// alternates modes and samples only this process (excluding Chrome).
func TestPageTiming(t *testing.T) {
	mode := os.Getenv("AB_MODE")
	if mode == "" {
		t.Skip("use scripts/performance.py")
	}
	var hits, ads atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case "/", "/commercial":
			w.Header().Set("Content-Type", "text/html")
			time.Sleep(100 * time.Millisecond)
			for i := 0; i < 12; i++ {
				fmt.Fprintf(w, `<script defer src="/asset.js?i=%d"></script>`, i)
			}
			if r.URL.Path == "/commercial" {
				for i := 0; i < 3; i++ {
					fmt.Fprintf(w, `<script defer src="/ads.bundle.js?i=%d"></script>`, i)
				}
			}
		case "/asset.js", "/ads.bundle.js":
			if r.URL.Path == "/asset.js" {
				hits.Add(1)
			} else {
				ads.Add(1)
				time.Sleep(50 * time.Millisecond)
			}
			w.Header().Set("Content-Type", "application/javascript")
			fmt.Fprint(w, "void 0")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var engine filters
	var startup time.Duration
	switch mode {
	case "base", "fetch":
	case "easylist", "all":
		names := []string{"easylist"}
		if mode == "all" {
			names = append(names, "easyprivacy", "ruadlist", "cookie", "annoyance")
		}
		var paths []string
		for _, n := range names {
			paths = append(paths, filepath.Join(os.Getenv("AB_LISTS"), n+".txt"))
		}
		start := time.Now()
		e, err := filter.Load(paths...)
		if err != nil {
			t.Fatal(err)
		}
		startup = time.Since(start)
		defer e.Close()
		engine = policy{e, config.Default()}
		if !engine.Blocked(srv.URL+"/ads.bundle.js?i=0", srv.URL+"/commercial", rules.TypeScript) {
			t.Fatal("ad fixture no longer matches rules")
		}
	default:
		t.Fatal("invalid AB_MODE")
	}
	err := run(t.Context(), filepath.Join(t.TempDir(), "profile"), true, func(c context.Context, version string) error {
		ctx, cancel := context.WithTimeout(c, 90*time.Second)
		defer cancel()
		out := map[string]any{}
		kit := kitSample != nil && os.Getenv("AB_KIT") == "1"
		var active time.Time
		var cpu time.Duration
		var stats *protection
		if mode != "base" {
			var m matcher = passThrough{}
			if engine != nil {
				m = engine
			}
			var err error
			if kit {
				m = kitMatcher(m, out)
			}
			stats, err = protect(ctx, m)
			if err != nil {
				return err
			}
			if engine != nil {
				if err = watchStyles(ctx, engine); err != nil {
					return err
				}
			}
		}
		samples := map[string][]float64{}
		// Interleave pages, discarding the first two pairs.
		for i := 0; i < 14; i++ {
			if i == 2 {
				fmt.Println("IDLE")
				if kit {
					start := time.Now()
					prior, _ := kitSample()
					time.Sleep(3 * time.Second)
					cpu, _ = kitSample()
					active = time.Now()
					out["idle_pct"] = 100 * float64(cpu-prior) / float64(active.Sub(start))
				} else {
					time.Sleep(3 * time.Second)
				}
				fmt.Println("ACTIVE")
			}
			for j := 0; j < 2; j++ {
				path := "/"
				var want int64
				if (i+j)%2 == 1 {
					path = "/commercial"
					if engine == nil {
						want = 3
					}
				}
				before, prior := hits.Load(), ads.Load()
				start := time.Now()
				if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL+path)); err != nil {
					return err
				}
				ms := float64(time.Since(start)) / 1e6
				if hits.Load()-before != 12 || ads.Load()-prior != want {
					return fmt.Errorf("%s unexpected hits %d ads %d", path, hits.Load()-before, ads.Load()-prior)
				}
				if i >= 2 {
					samples[path] = append(samples[path], ms)
				}
			}
		}
		if kit {
			end, peak := kitSample()
			out["peak_rss_mib"] = float64(peak) / (1 << 20)
			out["active_pct"] = 100 * float64(end-cpu) / float64(time.Since(active))
			if stats != nil {
				kitFinish()
			}
		}
		out["chrome"], out["pages"], out["startup_ms"] = version, samples, float64(startup)/1e6
		if stats != nil {
			if stats.failed.Load()+stats.fallback.Load() != 0 || (engine != nil && stats.blocked.Load() != 42) {
				return fmt.Errorf("invalid decisions %s", stats)
			}
			out["latency"] = stats.latency.snapshot()
		}
		data, err := json.Marshal(out)
		fmt.Println("RESULT", string(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
