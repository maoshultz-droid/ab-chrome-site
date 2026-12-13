// Package subscriptions keeps validated list snapshots and swaps running filters.
package subscriptions

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
)

const interval = 24 * time.Hour
const maxSize = 16 << 20

var catalog = map[string]string{
	"easylist":    "https://easylist.to/easylist/easylist.txt",
	"easyprivacy": "https://easylist.to/easylist/easyprivacy.txt",
	"ruadlist":    "https://easylist-downloads.adblockplus.org/ruadlist.txt",
	"cookie":      "https://secure.fanboy.co.nz/fanboy-cookiemonster.txt",
	"annoyance":   "https://easylist.to/easylist/fanboy-annoyance.txt",
}

type snapshot struct {
	Text, ETag, Modified string
	Digest               [32]byte
	Checked              time.Time
}

func read(path string) (s snapshot, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil || s.Text == "" || s.Digest != sha256.Sum256([]byte(s.Text)) {
		return snapshot{}, false
	}
	return s, true
}

func save(path string, s snapshot) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".list-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

type Options struct {
	Interval  time.Duration
	Custom    []string
	LegacyDir string
}
type Manager struct {
	refreshMu sync.Mutex
	digests   [][32]byte // ordered subscription hashes owned by the refresh loop
	opts      Options
	dir       string
	names     []string
	local     []string
	client    *http.Client
	mu        sync.RWMutex
	engine    *filter.Engine
}

func Open(ctx context.Context, dir, selection string, paths ...string) (*Manager, error) {
	return OpenWith(ctx, dir, selection, Options{Interval: interval}, paths...)
}

func OpenWith(ctx context.Context, dir, selection string, opts Options, paths ...string) (*Manager, error) {
	if selection == "default" {
		selection = "easylist,easyprivacy,ruadlist"
	}
	m := &Manager{dir: dir, opts: opts, local: opts.Custom, client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) >= 5 {
			return fmt.Errorf("unsafe or excessive redirects")
		}
		return nil
	}}}
	seen := map[string]bool{}
	for _, name := range strings.Split(selection, ",") {
		if catalog[name] == "" || seen[name] {
			return nil, fmt.Errorf("unknown or duplicate list %q", name)
		}
		seen[name] = true
		m.names = append(m.names, name)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		m.local = append(m.local, string(data))
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := m.refresh(ctx, time.Now()); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) download(ctx context.Context, name string, old snapshot, now time.Time) (snapshot, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, catalog[name], nil)
	if err != nil {
		return snapshot{}, err
	}
	if old.ETag != "" {
		req.Header.Set("If-None-Match", old.ETag)
	}
	if old.Modified != "" {
		req.Header.Set("If-Modified-Since", old.Modified)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return snapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 304 && old.Text != "" {
		old.Checked = now
		return old, nil
	}
	if resp.StatusCode != 200 {
		return snapshot{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return snapshot{}, err
	}
	text := string(data)
	if len(data) > maxSize || !strings.HasPrefix(text, "[Adblock") || !strings.Contains(text, "\n") {
		return snapshot{}, fmt.Errorf("invalid list header or size")
	}
	check, err := filter.Compile(text)
	if err != nil {
		return snapshot{}, err
	}
	check.Close()
	return snapshot{Text: text, Digest: sha256.Sum256(data), ETag: resp.Header.Get("ETag"), Modified: resp.Header.Get("Last-Modified"), Checked: now}, nil
}

func (m *Manager) list(ctx context.Context, name string, now time.Time, force bool) (snapshot, error) {
	path := filepath.Join(m.dir, name+".json")
	old, primary := read(path)
	if !primary {
		old, _ = read(path + ".bak")
	}
	if old.Text == "" && m.opts.LegacyDir != "" {
		legacy := filepath.Join(m.opts.LegacyDir, name+".json")
		old, _ = read(legacy)
		if old.Text == "" {
			old, _ = read(legacy + ".bak")
		}
		if old.Text != "" {
			if err := save(path, old); err != nil {
				return snapshot{}, err
			}
			primary = true
		}
	}
	if !force && old.Text != "" && m.opts.Interval == 0 {
		return old, nil
	}
	if !force && primary && !now.Before(old.Checked) && now.Sub(old.Checked) < m.opts.Interval {
		return old, nil
	}
	next, err := m.download(ctx, name, old, now)
	if err != nil {
		if force || old.Text == "" || ctx.Err() != nil {
			return snapshot{}, err
		}
		log.Printf("%s: %v, используется кэш", name, err)
		return old, nil
	}
	if primary && old.Digest != next.Digest {
		if err = save(path+".bak", old); err != nil {
			return snapshot{}, err
		}
	}
	if err = save(path, next); err != nil {
		return snapshot{}, err
	}
	return next, nil
}

func (m *Manager) refresh(ctx context.Context, now time.Time) error {
	return m.update(ctx, now, false)
}

func (m *Manager) Update(ctx context.Context) error { return m.update(ctx, time.Now(), true) }

func (m *Manager) update(ctx context.Context, now time.Time, force bool) error {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()
	var texts []string
	var digests [][32]byte
	for _, name := range m.names {
		s, err := m.list(ctx, name, now, force)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		texts = append(texts, s.Text)
		digests = append(digests, s.Digest)
	}
	// Custom rules are immutable during the session. Reuse indexes and
	// warm caches on 304 responses and failed updates with offline fallback.
	if len(digests) > 0 && slices.Equal(digests, m.digests) {
		return nil
	}
	next, err := filter.Compile(append(texts, m.local...)...)
	if err != nil {
		return err
	}
	m.mu.Lock()
	old := m.engine
	m.engine = next
	m.digests = digests
	m.mu.Unlock()
	if old != nil {
		old.Close()
	}
	return nil
}

func (m *Manager) Run(ctx context.Context) {
	for {
		delay := m.opts.Interval
		if delay == 0 {
			return
		}
		for _, name := range m.names {
			s, _ := read(filepath.Join(m.dir, name+".json"))
			delay = min(delay, time.Until(s.Checked.Add(m.opts.Interval)))
		}
		if delay <= 0 {
			delay = time.Hour
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
			if err := m.refresh(ctx, time.Now()); err != nil && ctx.Err() == nil {
				log.Print(err)
			}
		}
	}
}

func (m *Manager) Blocked(url, source string, k rules.RequestType) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.engine != nil && m.engine.Blocked(url, source, k)
}
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.engine != nil {
		m.engine.Close()
		m.engine = nil
	}
}

func (m *Manager) Styles(raw string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.engine == nil {
		return ""
	}
	return m.engine.Styles(raw)
}
