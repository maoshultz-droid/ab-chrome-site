package filter

import (
	"fmt"
	"strings"
	"testing"

	"github.com/AdguardTeam/urlfilter/rules"
)

func TestStyleCacheExceptions(t *testing.T) {
	e, err := Compile(`##.generic
example.org##.specific
@@||example.org/plain$elemhide
@@||example.org/special$generichide`)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for i := 0; i < 3; i++ {
		for _, tc := range []struct {
			path              string
			generic, specific bool
		}{
			{"/", true, true}, {"/plain", false, false}, {"/special", false, true},
		} {
			css := e.Styles("https://example.org" + tc.path)
			if strings.Contains(css, ".generic") != tc.generic || strings.Contains(css, ".specific") != tc.specific {
				t.Fatalf("%s: %q", tc.path, css)
			}
		}
	}
}

func TestCacheBounds(t *testing.T) {
	var c styleCache
	text := strings.Repeat("x", 1<<20)
	for i := 0; i < 50; i++ {
		c.store(styleKey{host: fmt.Sprint(i)}, text)
	}
	if c.bytes != maxCSS || len(c.entries) != 8 {
		t.Fatal(c.bytes, len(c.entries))
	}
	if _, ok := c.lookup(styleKey{host: "0"}); ok {
		t.Fatal("oldest entry not evicted")
	}
	for i := 0; i < 50; i++ {
		c.store(styleKey{host: fmt.Sprint(i)}, "")
	}
	if len(c.entries) != 32 || c.bytes != 0 {
		t.Fatal(len(c.entries), c.bytes)
	}
}

func TestDecisionCacheIsolation(t *testing.T) {
	e := testEngine(t)
	const ad = "https://ads.example.org/ad.js"
	const page = "https://example.net/"
	for i := 0; i < 10; i++ {
		if !e.Blocked(ad, page, rules.TypeScript) || e.Blocked(ad, page, rules.TypeImage) || e.Blocked(ad, "https://example.org", rules.TypeScript) {
			t.Fatal("cache mixed request contexts")
		}
	}
}

func BenchmarkUniqueRequests(b *testing.B) {
	e := testEngine(b)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		e.Blocked(fmt.Sprintf("https://ads.example.org/ad.js?id=%d", i), "https://example.net", rules.TypeScript)
	}
}

// BenchmarkLargeIndex intentionally avoids cache hits by varying the URL.
func BenchmarkLargeIndex(b *testing.B) {
	var list strings.Builder
	for i := 0; i < 200000; i++ {
		fmt.Fprintf(&list, "||s%d.example.org^\n", i)
	}
	e, err := Compile(list.String())
	if err != nil {
		b.Fatal(err)
	}
	defer e.Close()
	if got := e.network.RulesCount(); got != 200000 {
		b.Fatalf("indexed %d rules", got)
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		target := fmt.Sprintf("https://s%d.example.org/file.js?i=%d", i%200000, i)
		if !e.Blocked(target, "https://example.net/", rules.TypeScript) {
			b.Fatal("missed rule")
		}
	}
}
