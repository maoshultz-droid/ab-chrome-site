//go:build integration

package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
)

type faulty struct{ matcher }

func (f faulty) Blocked(url, source string, k rules.RequestType) bool {
	if strings.HasSuffix(url, "/panic.js") {
		panic("test")
	}
	if strings.HasSuffix(url, "/slow.js") {
		time.Sleep(time.Second)
		return true
	}
	return f.matcher.Blocked(url, source, k)
}

func TestNetwork(t *testing.T) {
	var pages, ads, good, done, recovered atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch path.Base(r.URL.Path) {
		case "ad.js":
			ads.Add(1)
		case "ok.js":
			good.Add(1)
			w.Header().Set("Content-Type", "application/javascript")
			fmt.Fprint(w, "window.ok=true")
		case "done":
			done.Add(1)
		case "panic.js", "slow.js":
			recovered.Add(1)
			w.Header().Set("Content-Type", "application/javascript")
		case "/", "frame":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			// Start the iframe after the parent scripts have finished so the
			// two documents never share an in-flight script request.
			fmt.Fprintf(w, `<script src="/%[1]d/ad.js"></script><script src="/%[1]d/ok.js"></script><script src="/%[1]d/panic.js"></script><script src="/%[1]d/slow.js"></script><script>if(window.ok)fetch('/done')</script>`, pages.Add(1))
			if r.URL.Path == "/" {
				fmt.Fprintf(w, `<iframe src="/%d/frame"></iframe>`, pages.Add(1))
			}
		}
	}))
	defer srv.Close()
	pageURL := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	path := filepath.Join(t.TempDir(), "rules")
	if err := os.WriteFile(path, []byte("/ad.js$script,domain=localhost\n/ok.js$script\n@@/ok.js$script\n"), 0600); err != nil {
		t.Fatal(err)
	}
	engine, err := filter.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	err = run(t.Context(), filepath.Join(t.TempDir(), "profile"), true, func(c context.Context, _ string) error {
		ctx, cancel := context.WithTimeout(c, 12*time.Second)
		defer cancel()
		stats, err := protect(ctx, faulty{engine})
		if err != nil {
			return err
		}
		defer func() {
			t.Logf("%s; server: ads=%d ok=%d done=%d recovered=%d", stats, ads.Load(), good.Load(), done.Load(), recovered.Load())
		}()
		// Finish each page and frame before moving focus to another target.
		for i := 0; i < 3; i++ {
			url := fmt.Sprintf("%s/?page=%d", pageURL, i)
			if i == 0 {
				if _, err = chromedp.Run(ctx, chromedp.Navigate(url)); err != nil {
					return err
				}
			} else {
				window := i == 2
				if _, err := cdp.Call(ctx, chromedp.FromContext(c).Browser, target.CreateTarget, target.CreateTargetParams{URL: url, NewWindow: &window}); err != nil {
					return err
				}
			}
			for done.Load() < int64(2*(i+1)) {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(20 * time.Millisecond):
				}
			}
		}
		measured := stats.latency.snapshot()
		if measured.Blocked.Samples != 6 || measured.Allowed.Samples < 6 || measured.Errors != 6 || measured.Timeouts != 6 || measured.Allowed.Total.MedianMS <= 0 {
			return fmt.Errorf("unexpected request timings: %+v", measured)
		}
		if ads.Load() != 0 || good.Load() != 6 || recovered.Load() != 12 || stats.blocked.Load() != 6 || stats.allowed.Load() < 6 || stats.fallback.Load() != 12 || stats.failed.Load() != 0 {
			return fmt.Errorf("unexpected network decisions")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
