//go:build integration

package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/subscriptions"
)

// Supply a changing subscription without relying on third-party network access.
// This non-parallel test restores the default transport after the session.
type stressList struct{ generation atomic.Int32 }

func (s *stressList) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "easylist.to" {
		return nil, fmt.Errorf("unexpected subscription %s", r.URL.Host)
	}
	body := fmt.Sprintf("[Adblock Plus 2.0]\n||generation%d.example.org^\n", s.generation.Add(1))
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestStress(t *testing.T) {
	if os.Getenv("AB_STRESS") != "1" {
		t.Skip("set AB_STRESS=1 to open 50 temporary tabs")
	}
	const tabs, rounds = 50, 120
	var list strings.Builder
	for i := 0; i < 199997; i++ {
		fmt.Fprintf(&list, "||s%d.example.org^\n", i)
	}
	list.WriteString("/sponsor.js$xmlhttprequest\n##.sponsor\n")
	start := time.Now()
	previous := http.DefaultTransport
	http.DefaultTransport = &stressList{}
	defer func() { http.DefaultTransport = previous }()
	engine, err := subscriptions.OpenWith(t.Context(), t.TempDir(), "easylist", subscriptions.Options{Custom: []string{list.String()}})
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
		updated := false
		for done.Load() < tabs {
			select {
			case <-ctx.Done():
				sample()
				return ctx.Err()
			case <-tick.C:
				if !updated {
					if err := engine.Update(ctx); err != nil {
						return err
					}
					updated = engine.Blocked("https://generation2.example.org/a.js", "", rules.TypeScript) && !engine.Blocked("https://generation1.example.org/a.js", "", rules.TypeScript)
					if !updated {
						return fmt.Errorf("subscription did not switch")
					}
					t.Log("replaced subscription during load")
				}
				sample()
			case <-time.After(time.Second):
			}
		}
		t.Log(stats.String())
		if !updated || stats.latency.snapshot().Blocked.Samples != tabs*rounds || ads.Load() != 0 || stats.blocked.Load() != tabs*rounds || ok.Load() != tabs*rounds || stats.failed.Load() != 0 || stats.fallback.Load() != 0 {
			return fmt.Errorf("unexpected decisions: ads=%d ok=%d", ads.Load(), ok.Load())
		}
		return nil
	})
	sample()
	if err != nil {
		t.Fatal(err)
	}
}
