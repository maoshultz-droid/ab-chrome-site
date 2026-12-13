package filter

import (
	"fmt"
	"strings"
	"testing"
)

func TestStyles(t *testing.T) {
	e, err := Compile(`##.global
example.org##.local
news.example.org#@#.global
~example.org##.other
example.org##.local
example.org##.attack{color:red}
example.org##+js(foo)
@@||plain.example.org^$elemhide
@@||special.example.org^$generichide`)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for host, want := range map[string]string{"news.example.org": ".local", "example.org": ".global.local", "outside.net": ".global.other", "plain.example.org": "", "special.example.org": ".local"} {
		got := strings.ReplaceAll(e.Styles("https://"+host+"/"), "{display:none!important}\n", "")
		if got != want {
			t.Errorf("%s: got %q want %q", host, got, want)
		}
	}
	if e.Styles("chrome://settings") != "" {
		t.Fatal("internal page styled")
	}
}
func BenchmarkStyles(b *testing.B) {
	var list strings.Builder
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&list, "##.ad%d\n", i)
	}
	e, err := Compile(list.String())
	if err != nil {
		b.Fatal(err)
	}
	defer e.Close()
	b.ReportAllocs()
	for b.Loop() {
		e.Styles("https://example.org/")
	}
}
