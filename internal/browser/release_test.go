//go:build integration

package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
)

// A synthetic sign-in uses no real account or browser data.
func TestReleaseSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/login":
			if r.Method != "POST" || r.FormValue("name") != "demo" {
				http.Error(w, "invalid", 400)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "demo", Value: "ok", HttpOnly: true, Path: "/", MaxAge: 600})
			http.Redirect(w, r, "/account", 303)
		case "/account":
			c, err := r.Cookie("demo")
			if err != nil || c.Value != "ok" {
				http.Error(w, "no session", 401)
				return
			}
			fmt.Fprint(w, `<title>account</title><video muted playsinline></video><canvas></canvas><script>
    let v=document.querySelector("video"),c=document.querySelector("canvas");
    v.srcObject=c.captureStream(15);
    v.onplaying=()=>document.title="playing";
    setInterval(()=>c.getContext("2d").fillRect(0,0,10,10),80);
    v.play()</script>`)
		default:
			fmt.Fprint(w, `<form action="/login" method="post"><input name="name" value="demo"><button>Go</button></form><script>setTimeout(()=>document.forms[0].submit(),200)</script>`)
		}
	}))
	defer srv.Close()
	engine, err := filter.Compile("/ads.js$script")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	profile := filepath.Join(t.TempDir(), "profile")
	for _, path := range []string{"/", "/account"} {
		err = run(t.Context(), profile, true, func(c context.Context, _ string) error {
			ctx, cancel := context.WithTimeout(c, 15*time.Second)
			defer cancel()
			if _, err := protect(ctx, engine); err != nil {
				return err
			}
			if _, err := os.Stat(filepath.Join(profile, "DevToolsActivePort")); !os.IsNotExist(err) {
				return fmt.Errorf("unexpected debugging port file: %v", err)
			}
			if _, err := chromedp.Run(ctx, chromedp.Navigate(srv.URL+path)); err != nil {
				return err
			}
			for ctx.Err() == nil {
				title, e := chromedp.Run(ctx, chromedp.Title())
				if e == nil && title == "playing" {
					return nil
				}
				time.Sleep(100 * time.Millisecond)
			}
			return ctx.Err()
		})
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
}
