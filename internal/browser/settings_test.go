//go:build integration

package browser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
)

func TestSettingsSession(t *testing.T) {
	root := t.TempDir()
	dirs := config.Paths{Root: root, Profile: filepath.Join(root, "profile"), Cache: filepath.Join(root, "cache"), Logs: filepath.Join(root, "logs")}
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"subscriptions":[],"custom_rules":["||private.example^","##.sponsor"],"log_file":true,"statistics":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(root, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- launch(ctx, cfg, dirs, true, nil) }()
	path := filepath.Join(dirs.Logs, "abchrome.log")
	for {
		select {
		case err := <-done:
			t.Fatalf("early exit: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(50 * time.Millisecond):
			data, _ := os.ReadFile(path)
			if strings.Contains(string(data), "start network=true cosmetic=true") {
				cancel()
				if err := <-done; err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil || strings.Count(string(data), "\n") != 2 || !strings.Contains(string(data), "stop") || strings.Contains(string(data), "private.example") {
					t.Fatalf("unexpected journal %s: %v", data, err)
				}
				return
			}
		}
	}
}

func TestMenuSession(t *testing.T) {
	root := t.TempDir()
	dirs := config.Paths{Root: root, Profile: filepath.Join(root, "profile"), Cache: filepath.Join(root, "cache"), Logs: filepath.Join(root, "logs")}
	cfg := config.Default()
	cfg.Subscriptions = nil
	cfg.CustomRules = []string{"||ads.example.org^", "##.ad"}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	events := make(chan desktop.Event, 16)
	commands := make(chan desktop.Command)
	control := &controlledFilters{Controller: &desktop.Controller{Commands: commands, Emit: func(e desktop.Event) { events <- e }}}
	done := make(chan error, 1)
	go func() { done <- launch(ctx, cfg, dirs, true, control) }()
	for _, step := range []struct {
		cmd, status string
		enabled     bool
	}{{"", "active", true}, {"pause", "paused", false}, {"resume", "active", true}} {
		if step.cmd != "" {
			select {
			case commands <- desktop.Command(step.cmd):
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
		for {
			select {
			case line := <-events:
				if string(line.State) != step.status {
					continue
				}
			case err := <-done:
				t.Fatalf("early exit %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			break
		}
		if control.Blocked("https://ads.example.org/ad.js", "https://site.example/", rules.TypeScript) != step.enabled || (control.Styles("https://site.example/") != "") != step.enabled {
			t.Fatal("unexpected filter state", step.status)
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
