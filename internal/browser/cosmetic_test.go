//go:build integration

package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
	"github.com/maoshultz-droid/ab-chrome/internal/subscriptions"
)

func TestCosmetic(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<body><div class="ab-test-banner"></div><div class="ab-test-local">local</div><div class="ab-test-keep">keep</div>`)
		if r.URL.Path == "/" {
			fmt.Fprint(w, `<iframe src="/frame"></iframe>`)
		}
	}))
	defer s.Close()
	const list = "##.ab-test-banner\n##.ab-test-keep\nlocalhost##.ab-test-local\nlocalhost#@#.ab-test-keep\n"
	// Exercise a full-sized generic stylesheet even on loopback.
	large := strings.Builder{}
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&large, "##.placeholder-%d\n", i)
	}
	local, err := filter.Compile(large.String(), list)
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	var engine filters = local
	live := os.Getenv("AB_LIVE") == "1"
	if live {
		dir := t.TempDir()
		path := filepath.Join(dir, "custom.txt")
		if err := os.WriteFile(path, []byte(list+"localhost##.ab-test-banner\n"), 0600); err != nil {
			t.Fatal(err)
		}
		m, err := subscriptions.Open(t.Context(), dir, "default", path)
		if err != nil {
			t.Fatal(err)
		}
		defer m.Close()
		engine = m
	}
	err = run(t.Context(), filepath.Join(t.TempDir(), "profile"), true, func(c context.Context, _ string) error {
		ctx, cancel := context.WithTimeout(c, 12*time.Second)
		defer cancel()
		if _, err := protect(ctx, engine); err != nil {
			return err
		}
		if err := watchStyles(ctx, engine); err != nil {
			return err
		}
		url := strings.Replace(s.URL, "127.0.0.1", "localhost", 1)
		check := func(tab context.Context, address string, local bool) error {
			start := time.Now()
			if _, err := chromedp.Run(tab, chromedp.Navigate(address)); err != nil {
				return err
			}
			expr := fmt.Sprintf(`[document,frames[0].document].every(doc=>{
 const hidden=sel=>doc.defaultView.getComputedStyle(doc.querySelector(sel)).display==='none';
 return hidden('.ab-test-banner') && hidden('.ab-test-local')===%t && hidden('.ab-test-keep')===%t
 })`, local, !local)
			for {
				ok, err := chromedp.Run(tab, chromedp.Evaluate[bool](expr))
				if err != nil {
					return err
				}
				if ok {
					t.Logf("Navigation until styles visible in page and iframe: %s", time.Since(start))
					break
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(25 * time.Millisecond):
				}
			}
			ok, err := chromedp.Run(tab, chromedp.Evaluate[bool](`history.pushState({},'', '/spa');document.body.innerHTML='<div class="ab-test-banner">late</div>';getComputedStyle(document.querySelector('.ab-test-banner')).display==='none'`))
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("visible SPA banner")
			}
			return nil
		}
		if err := check(ctx, url, true); err != nil {
			return err
		}
		// RU AdList disables generic hiding on loopback. Test generic rules
		// separately with the deterministic fixture and domain rules with live lists.
		if !live {
			if err := check(ctx, s.URL, false); err != nil {
				return err
			}
		}
		tab, closeTab := chromedp.NewContext(ctx)
		defer closeTab()
		return check(tab, url, true)
	})
	if err != nil {
		t.Fatal(err)
	}
}
