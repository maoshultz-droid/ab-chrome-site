package filter

import (
	"net/url"
	"strings"

	"github.com/AdguardTeam/urlfilter/filterlist"
	"github.com/AdguardTeam/urlfilter/rules"
)

// Empty key holds generic selectors, including those with negative domains.
type cosmetics map[string][]*rules.CosmeticRule

func indexCosmetics(storage *filterlist.RuleStorage) cosmetics {
	idx := cosmetics{}
	scan := storage.NewRuleStorageScanner()
	for scan.Scan() {
		raw, _ := scan.Rule()
		r, ok := raw.(*rules.CosmeticRule)
		if !ok || r.Type != rules.CosmeticElementHiding || r.ExtendedCSS || !safeSelector(r.Content) {
			continue
		}
		domains := r.GetPermittedDomains()
		if len(domains) == 0 {
			idx[""] = append(idx[""], r)
		}
		for _, d := range domains {
			idx[strings.ToLower(d)] = append(idx[strings.ToLower(d)], r)
		}
	}
	return idx
}

// Never accept declarations, at-rules, escapes or comments from subscriptions.
func safeSelector(s string) bool {
	if s == "" || len(s) > 2048 || strings.HasPrefix(strings.TrimSpace(s), "+") {
		return false
	}
	return !strings.ContainsAny(s, "{};@\\\r\n\x00") && !strings.Contains(s, "/*") && !strings.Contains(strings.ToLower(s), "url(")
}

func (e *Engine) Styles(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return ""
	}
	generic := true
	for _, r := range e.network.MatchAll(rules.NewRequest(raw, raw, rules.TypeDocument)) {
		if !r.Whitelist {
			continue
		}
		if r.IsOptionEnabled(rules.OptionElemhide) {
			return ""
		}
		if r.IsOptionEnabled(rules.OptionGenerichide) {
			generic = false
		}
	}
	// URL-specific exceptions must be evaluated before consulting the host cache.
	key := styleKey{strings.Clone(host), generic}
	if text, ok := e.styles.lookup(key); ok {
		return text
	}
	// Collect exceptions before rendering, independent of list order.
	groups := [][]*rules.CosmeticRule{e.cosmetic[""]}
	for d := host; d != ""; {
		groups = append(groups, e.cosmetic[d])
		_, d, _ = strings.Cut(d, ".")
	}
	capacity := 0
	if generic {
		capacity = len(groups[0])
	}
	skip := make(map[string]bool, capacity)
	for _, group := range groups {
		for _, r := range group {
			if r.Whitelist && r.Match(host) {
				skip[r.Content] = true
			}
		}
	}
	var css strings.Builder
	if generic {
		css.Grow(40 * len(groups[0]))
	}
	for i, group := range groups {
		if i == 0 && !generic {
			continue
		}
		for _, r := range group {
			if !r.Whitelist && !skip[r.Content] && r.Match(host) {
				skip[r.Content] = true
				css.WriteString(r.Content)
				css.WriteString("{display:none!important}\n")
			}
		}
	}
	text := strings.Clone(css.String())
	e.styles.store(key, text)
	return text
}
