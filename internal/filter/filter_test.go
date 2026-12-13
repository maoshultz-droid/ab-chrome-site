package filter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AdguardTeam/urlfilter/rules"
)

func fixture(t testing.TB, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func testEngine(t testing.TB) *Engine {
	t.Helper()
	e, err := Load(fixture(t, "||ads.example.org^$script,third-party\n"), fixture(t, "@@||ads.example.org/allowed.js$script\n"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	})
	return e
}
func TestBlocked(t *testing.T) {
	e := testEngine(t)
	for _, tc := range []struct {
		url, source string
		kind        rules.RequestType
		want        bool
	}{
		{"https://ads.example.org/ad.js", "https://example.net", rules.TypeScript, true},
		{"https://ads.example.org/allowed.js", "https://example.net", rules.TypeScript, false},
		{"https://ads.example.org/ad.js", "https://example.org", rules.TypeScript, false},
		{"https://ads.example.org/ad.js", "https://example.net", rules.TypeImage, false},
		{"https://cdn.example.org/ad.js", "https://example.net", rules.TypeScript, false},
	} {
		if got := e.Blocked(tc.url, tc.source, tc.kind); got != tc.want {
			t.Errorf("%+v got %t", tc, got)
		}
	}
}
func TestEmptyList(t *testing.T) {
	if e, err := Load(fixture(t, "! comment")); err == nil {
		e.Close()
		t.Fatal("accepted empty list")
	}
}
func BenchmarkBlocked(b *testing.B) {
	e := testEngine(b)
	b.ReportAllocs()
	for b.Loop() {
		e.Blocked("https://ads.example.org/ad.js", "https://example.net", rules.TypeScript)
	}
}
