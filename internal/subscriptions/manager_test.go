package subscriptions

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
)

func TestUpdates(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n > 1 && (r.Header.Get("If-None-Match") != "tag" || r.Header.Get("If-Modified-Since") != "date") {
			t.Error("missing validators")
		}
		w.Header().Set("ETag", "tag")
		w.Header().Set("Last-Modified", "date")
		switch n {
		case 1:
			w.Write([]byte("[Adblock Plus 2.0]\n||one.example^\n"))
		case 2:
			w.WriteHeader(304)
		case 3:
			w.Write([]byte("<html>error</html>"))
		case 4:
			w.Write([]byte("[Adblock Plus 2.0]\n||two.example^\n"))
		default:
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	catalog["test"] = srv.URL
	defer delete(catalog, "test")
	dir := t.TempDir()
	ctx := t.Context()
	m, err := Open(ctx, dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	stop := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-stop:
				return
			default:
				m.Blocked("https://one.example/a", "", rules.TypeScript)
			}
		}
	}()
	defer func() { close(stop); <-finished }()
	start := time.Now()
	check := func(day int, host string) {
		t.Helper()
		if err := m.refresh(ctx, start.Add(time.Duration(day)*interval)); err != nil {
			t.Fatal(err)
		}
		if !m.Blocked("https://"+host+".example/a", "https://page.example", rules.TypeScript) {
			t.Fatal(day, host)
		}
	}
	initial := m.engine
	check(0, "one")
	if calls.Load() != 1 {
		t.Fatal("fresh cache downloaded again")
	}
	check(1, "one")
	check(2, "one")
	if initial != m.engine {
		t.Fatal("unchanged subscriptions recompiled")
	}
	check(3, "two")
	if initial == m.engine {
		t.Fatal("stale index after rule change")
	}
	if m.Blocked("https://one.example/a", "", rules.TypeScript) {
		t.Fatal("old rules still active")
	}
	check(4, "two")
	if err = os.WriteFile(filepath.Join(dir, "test.json"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	check(5, "one")
	srv.Close()
	offline, err := Open(ctx, dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer offline.Close()
	if !offline.Blocked("https://one.example/a", "", rules.TypeScript) {
		t.Fatal("offline fallback failed")
	}
}

func TestUnknown(t *testing.T) {
	if _, err := Open(context.Background(), t.TempDir(), "../unknown"); err == nil {
		t.Fatal("invalid list accepted")
	}
}

func TestLiveLists(t *testing.T) {
	if os.Getenv("AB_LIVE") != "1" {
		t.Skip("set AB_LIVE=1 to download subscriptions")
	}
	m, err := Open(t.Context(), t.TempDir(), "easylist,easyprivacy,ruadlist,cookie,annoyance")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	start := time.Now()
	css := m.Styles("https://example.org/")
	if len(css) == 0 {
		t.Fatal("no generic styles")
	}
	t.Logf("Generated %d bytes of CSS in %s", len(css), time.Since(start))
}

func TestFrozenLegacyCache(t *testing.T) {
	legacy := t.TempDir()
	dir := t.TempDir()
	text := "[Adblock Plus 2.0]\n||old.example^"
	s := snapshot{Text: text, Digest: sha256.Sum256([]byte(text))}
	if err := save(filepath.Join(legacy, "example.json"), s); err != nil {
		t.Fatal(err)
	}
	catalog["example"] = "https://offline.invalid"
	defer delete(catalog, "example")
	m, err := OpenWith(t.Context(), dir, "example", Options{LegacyDir: legacy, Custom: []string{"##.custom"}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, ok := read(filepath.Join(dir, "example.json")); !ok || m.Styles("https://page.example") == "" {
		t.Fatal("cache migration or custom rules failed")
	}
	m.Run(t.Context())
}

func TestManualUpdate(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.Write([]byte("[Adblock Plus 2.0]\n||one.example^"))
		case 2:
			w.Write([]byte("[Adblock Plus 2.0]\n||two.example^"))
		default:
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	catalog["manual"] = srv.URL
	defer delete(catalog, "manual")
	m, err := OpenWith(t.Context(), t.TempDir(), "manual", Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err = m.Update(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = m.Update(t.Context()); err == nil {
		t.Fatal("failed update reported success")
	}
	if !m.Blocked("https://two.example/x", "", rules.TypeScript) {
		t.Fatal("manual update lost")
	}
}
