package filter

import (
	"crypto/sha256"
	"encoding/binary"
	"sync"

	"github.com/AdguardTeam/urlfilter/rules"
)

// The cache belongs to one immutable ruleset. Direct mapping bounds memory
// even for pages generating a unique URL per request.
type decisionKey struct {
	target, source [32]byte
	kind           rules.RequestType
}
type decision struct {
	key     decisionKey
	blocked bool
}
type decisionCache struct {
	mu      sync.Mutex
	entries [4096]decision
}

func (c *decisionCache) lookup(k decisionKey) (bool, bool) {
	c.mu.Lock()
	v := c.entries[binary.LittleEndian.Uint32(k.target[:])%uint32(len(c.entries))]
	c.mu.Unlock()
	return v.blocked, v.key == k
}
func (c *decisionCache) store(k decisionKey, b bool) {
	c.mu.Lock()
	c.entries[binary.LittleEndian.Uint32(k.target[:])%uint32(len(c.entries))] = decision{k, b}
	c.mu.Unlock()
}
func keyFor(target, source string, kind rules.RequestType) decisionKey {
	return decisionKey{sha256.Sum256([]byte(target)), sha256.Sum256([]byte(source)), kind}
}

type styleKey struct {
	host    string
	generic bool
}
type sheet struct {
	key  styleKey
	text string
}
type styleCache struct {
	mu      sync.Mutex
	entries []sheet
	bytes   int
}

func (c *styleCache) lookup(k styleKey) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, v := range c.entries {
		if v.key == k {
			return v.text, true
		}
	}
	return "", false
}

const maxCSS = 8 << 20

func (c *styleCache) store(k styleKey, text string) {
	if len(text) > maxCSS || len(k.host) > 253 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, v := range c.entries {
		if v.key == k {
			return
		}
	}
	for len(c.entries) >= 32 || c.bytes+len(text) > maxCSS {
		c.bytes -= len(c.entries[0].text)
		c.entries[0] = sheet{}
		c.entries = c.entries[1:]
	}
	c.entries = append(c.entries, sheet{k, text})
	c.bytes += len(text)
}
