//go:build integration

package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/platform"
)

func TestSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<title>AB</title>") }))
	defer srv.Close()
	root := t.TempDir()
	p := filepath.Join(root, "profile")
	for i := 0; i < 3; i++ {
		if i == 1 && runtime.GOOS == "linux" {
			dirs := platform.Paths{Root: root, Profile: filepath.Join(root, "data", "profile"), Logs: filepath.Join(root, "state", "logs")}
			if err := dirs.Migrate(); err != nil {
				t.Fatal(err)
			}
			p = dirs.Profile
		}
		err := run(t.Context(), p, true, func(c context.Context, version string) error {
			if version == "" {
				return fmt.Errorf("missing version")
			}
			ctx, cancel := context.WithTimeout(c, 10*time.Second)
			defer cancel()
			if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL)); err != nil {
				return err
			}
			expr := "localStorage.getItem('marker')"
			if i == 0 {
				expr = "localStorage.setItem('marker','saved');" + expr
			}
			value, err := chromedp.Run(ctx, chromedp.Evaluate[string](expr))
			if err != nil {
				return err
			}
			if value != "saved" {
				return fmt.Errorf("lost marker on run %d", i)
			}
			if i == 1 {
				b := chromedp.FromContext(c).Browser
				if err = b.Process().Kill(); err != nil {
					return err
				}
				select {
				case <-b.LostConnection:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
}
