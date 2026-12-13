//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/platform"
)

func TestChromium(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<title>AB</title>") }))
	defer srv.Close()
	exe, err := platform.FindChrome()
	if err != nil {
		t.Fatal(err)
	}
	opts := []chromedp.ExecAllocatorOption{chromedp.ExecPath(exe), chromedp.UserDataDir(t.TempDir()), chromedp.Headless, chromedp.NoFirstRun, chromedp.NoDefaultBrowserCheck}
	a, stop := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stop()
	c, closeBrowser := chromedp.NewContext(a)
	defer closeBrowser()
	ctx, cancel := context.WithTimeout(c, 20*time.Second)
	defer cancel()
	if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL)); err != nil {
		t.Fatal(err)
	}
	title, err := chromedp.Run(ctx, chromedp.Title())
	if err != nil {
		t.Fatal(err)
	}
	if title != "AB" {
		t.Fatalf("unexpected title %q", title)
	}
}
