package browser

import (
	"testing"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
)

func TestPolicy(t *testing.T) {
	engine, err := filter.Compile("||ads.example.net^\n##.ad")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	p := policy{engine, config.Default()}
	p.settings.Allowlist = []string{"example.org"}
	const target = "https://ads.example.net/ad.js"
	const allowed = "https://sub.example.org/"
	const page = "https://other.example/"
	if p.Blocked(target, allowed, rules.TypeScript) || p.Styles(allowed) != "" {
		t.Fatal("filtered allowed site")
	}
	if !p.Blocked(target, page, rules.TypeScript) || p.Styles(page) == "" {
		t.Fatal("unrelated site bypassed")
	}
	p.settings.Cosmetic = false
	if p.Styles(page) != "" || !p.Blocked(target, page, rules.TypeScript) {
		t.Fatal("cosmetic switch")
	}
	p.settings.Network = false
	if p.Blocked(target, page, rules.TypeScript) {
		t.Fatal("network switch")
	}
}
