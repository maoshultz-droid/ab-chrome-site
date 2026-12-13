// Package config stores per-user settings separately from Chrome's profile.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/maoshultz-droid/ab-chrome/internal/platform"
	"golang.org/x/net/idna"
)

type Settings struct {
	Enabled           bool     `json:"enabled"`
	Network           bool     `json:"network"`
	Cosmetic          bool     `json:"cosmetic"`
	Subscriptions     []string `json:"subscriptions"`
	Updates           bool     `json:"updates"`
	DisableAppUpdates bool     `json:"disable_app_updates,omitempty"`
	IntervalHours     int      `json:"interval_hours"`
	Statistics        bool     `json:"statistics"`
	LogFile           bool     `json:"log_file"`
	Allowlist         []string `json:"allowlist"`
	CustomRules       []string `json:"custom_rules"`
}

func Default() Settings {
	return Settings{Enabled: true, Network: true, Cosmetic: true, Subscriptions: []string{"easylist", "easyprivacy", "ruadlist"}, Updates: true, IntervalHours: 24, Statistics: true, Allowlist: []string{}, CustomRules: []string{}}
}

type Paths = platform.Paths

func Locations() (Paths, error) { return platform.Locations() }

func domain(host string) (string, error) {
	d, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.ToLower(host), "."))
	if err != nil || d == "" || strings.Contains(d, "..") || strings.HasPrefix(d, ".") {
		return "", errors.New("invalid allowlist domain")
	}
	return d, nil
}

func (s Settings) Allows(raw string) bool {
	if len(s.Allowlist) == 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host, err := domain(u.Hostname())
	if err != nil {
		return false
	}
	for _, d := range s.Allowlist {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func Load(root string, reset bool) (Settings, error) {
	s := Default()
	if err := os.MkdirAll(root, 0700); err != nil {
		return s, err
	}
	path := filepath.Join(root, "config.json")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return s, err
	}
	if err != nil || reset {
		if err == nil {
			backup, e := os.CreateTemp(root, "config-backup-*.json")
			if e != nil {
				return s, e
			}
			_, e = backup.Write(data)
			closeErr := backup.Close()
			if e != nil {
				return s, e
			}
			if closeErr != nil {
				return s, closeErr
			}
		}
		return s, write(root, s)
	}
	return Parse(data)
}

// Save validates and normalizes settings before replacing the current file.
func Save(root string, data []byte) error {
	s, err := Parse(data)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	return write(root, s)
}

func write(root string, s Settings) error {
	f, e := os.CreateTemp(root, ".config-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	e = enc.Encode(s)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(root, "config.json"))

}

func Parse(data []byte) (Settings, error) {
	s := Default()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return s, errors.New("config.json: expected a JSON object")
	}
	for key, value := range fields {
		if string(value) == "null" {
			return s, fmt.Errorf("config.json: %s cannot be null", key)
		}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("config.json: %w", err)
	}
	if s.IntervalHours < 1 || s.IntervalHours > 8760 {
		return s, errors.New("interval_hours must be 1..8760")
	}
	for i, name := range s.Allowlist {
		d, e := domain(name)
		if e != nil {
			return s, fmt.Errorf("allowlist[%d]: %w", i, e)
		}
		s.Allowlist[i] = d
	}
	return s, nil
}
