// Package filter evaluates network rules locally without fetching the target URL.
package filter

import (
	"fmt"
	"os"

	"github.com/AdguardTeam/urlfilter"
	"github.com/AdguardTeam/urlfilter/filterlist"
	"github.com/AdguardTeam/urlfilter/rules"
)

type Engine struct {
	decisions decisionCache
	styles    styleCache
	storage   *filterlist.RuleStorage
	network   *urlfilter.NetworkEngine
	cosmetic  cosmetics
}

func Load(paths ...string) (*Engine, error) {
	var texts []string
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		texts = append(texts, string(data))
	}
	return Compile(texts...)
}

func Compile(texts ...string) (*Engine, error) {
	var lists []filterlist.Interface
	for i, data := range texts {
		lists = append(lists, filterlist.NewString(&filterlist.StringConfig{ID: rules.ListID(i + 1), RulesText: data}))
	}
	storage, err := filterlist.NewRuleStorage(lists)
	if err != nil {
		return nil, err
	}
	network := urlfilter.NewNetworkEngine(storage)
	cosmetic := indexCosmetics(storage)
	if network.RulesCount() == 0 && len(cosmetic) == 0 {
		storage.Close()
		return nil, fmt.Errorf("no supported rules loaded")
	}
	return &Engine{storage: storage, network: network, cosmetic: cosmetic}, nil
}
func (e *Engine) Close() error { return e.storage.Close() }
func (e *Engine) Blocked(target, source string, kind rules.RequestType) bool {
	key := keyFor(target, source, kind)
	if blocked, ok := e.decisions.lookup(key); ok {
		return blocked
	}
	rule, ok := e.network.Match(rules.NewRequest(target, source, kind))
	blocked := ok && !rule.Whitelist
	e.decisions.store(key, blocked)
	return blocked
}
