//go:build integration

package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
)

func TestStress(t *testing.T) {
	if os.Getenv("AB_STRESS") != "1" {
		t.Skip("set AB_STRESS=1 to open 50 temporary tabs")
	}
	const tabs, rounds = 50, 120
	var list strings.Builder
	for i := 0; i < 199998; i++ {
		fmt.Fprintf(&list, "||s%d.example.org^\n", i)
	}
	list.WriteString("/sponsor.js$xmlhttprequest\n##.sponsor\n")
	start := time.Now()
	engine, err := filter.Compile(list.String())
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	t.Logf("compile: %s", time.Since(start))
	var ads, ok, done atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case "/":
			fmt.Fprintf(w, `<div class="sponsor">ad</div><script>
 (async()=>{for(let i=0;i<%d;i++){
 try{await fetch('/sponsor.js');return}catch{}
 await (await fetch('/ok?i='+i)).text()
 }
 if(getComputedStyle(document.querySelector('.sponsor')).display==='none')await fetch('/done')
 })()</script>`, rounds)
		case "/sponsor.js":
			ads.Add(1)
		case "/ok":
			time.Sleep(time.Second)
			ok.Add(1)
			fmt.Fprint(w, "ok")
		case "/done":
			done.Add(1)
		}
	})
	// Avoid Chrome's six-connection HTTP/1.1 limit per origin.
	var servers [10]*httptest.Server
	for i := range servers {
		servers[i] = httptest.NewServer(handler)
		defer servers[i].Close()
	}
	sample := func() {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		t.Logf("heap %.1f MiB goroutines %d allowed probes %d completed %d", float64(m.HeapAlloc)/(1<<20), runtime.NumGoroutine(), ok.Load(), done.Load())
	}
	sample()
	err = run(t.Context(), filepath.Join(t.TempDir(), "profile"), true, func(c context.Context, _ string) error {
		ctx, cancel := context.WithTimeout(c, 4*time.Minute)
		defer cancel()
		stats, err := protect(ctx, engine)
		if err != nil {
			return err
		}
		if err = watchStyles(ctx, engine); err != nil {
			return err
		}
		for i := 0; i < tabs; i++ {
			if _, err = cdp.Call(ctx, chromedp.FromContext(ctx).Browser, target.CreateTarget, target.CreateTargetParams{URL: fmt.Sprintf("%s/?tab=%d", servers[i%len(servers)].URL, i)}); err != nil {
				return err
			}
		}
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for done.Load() < tabs {
			select {
			case <-ctx.Done():
				sample()
				return ctx.Err()
			case <-tick.C:
				sample()
			case <-time.After(time.Second):
			}
		}
		t.Log(stats.String())
		if ads.Load() != 0 || stats.blocked.Load() != tabs*rounds || ok.Load() != tabs*rounds || stats.failed.Load() != 0 || stats.fallback.Load() != 0 {
			return fmt.Errorf("unexpected decisions: ads=%d ok=%d", ads.Load(), ok.Load())
		}
		return nil
	})
	sample()
	if err != nil {
		t.Fatal(err)
	}
}

// TestPageTiming compares identical unblocked pages, including CDP overhead.
// Use medians to reduce sensitivity to outliers on shared machines.
func TestPageTiming(t *testing.T) {
	if os.Getenv("AB_STRESS") != "1" {
		t.Skip("set AB_STRESS=1 to measure navigation")
	}
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case "/":
			time.Sleep(100 * time.Millisecond)
			for i := 0; i < 12; i++ {
				fmt.Fprintf(w, `<script defer src="/asset.js?i=%d"></script>`, i)
			}
		case "/asset.js":
			hits.Add(1)
			w.Header().Set("Content-Type", "application/javascript")
			fmt.Fprint(w, "void 0")
		}
	}))
	defer srv.Close()
	e, err := filter.Compile("/sponsor.js$script\n##.sponsor")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	err = run(t.Context(), filepath.Join(t.TempDir(), "profile"), true, func(c context.Context, _ string) error {
		ctx, cancel := context.WithTimeout(c, time.Minute)
		defer cancel()
		for _, enabled := range []bool{false, true} {
			if enabled {
				if _, err := protect(ctx, e); err != nil {
					return err
				}
				if err := watchStyles(ctx, e); err != nil {
					return err
				}
			}
			var samples []time.Duration
			for i := 0; i < 16; i++ {
				before := hits.Load()
				start := time.Now()
				if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL)); err != nil {
					return err
				}
				if hits.Load()-before != 12 {
					return fmt.Errorf("missing page resources")
				}
				if i > 0 {
					samples = append(samples, time.Since(start))
				}
			}
			slices.Sort(samples)
			t.Logf("filtering=%t median navigation=%s", enabled, samples[len(samples)/2])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
