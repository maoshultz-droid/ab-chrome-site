// Package browser owns an isolated Chrome instance on macOS, Linux and Windows.
package browser

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"strings"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/chromedp"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
	"github.com/maoshultz-droid/ab-chrome/internal/platform"
	"github.com/maoshultz-droid/ab-chrome/internal/subscriptions"
)

type filters interface {
	matcher
	styler
}

type policy struct {
	filters
	settings config.Settings
}

func (p policy) Blocked(target, source string, kind rules.RequestType) bool {
	if kind == rules.TypeDocument {
		source = target
	}
	return p.settings.Network && !p.settings.Allows(source) && p.filters.Blocked(target, source, kind)
}
func (p policy) Styles(raw string) string {
	if !p.settings.Cosmetic || p.settings.Allows(raw) {
		return ""
	}
	return p.filters.Styles(raw)
}

func Launch(ctx context.Context, cfg config.Settings, paths ...string) error {
	dirs, err := config.Locations()
	if err != nil {
		return err
	}
	return launch(ctx, cfg, dirs, false, nil, paths...)
}

func launch(ctx context.Context, cfg config.Settings, dirs config.Paths, headless bool, control *controlledFilters, paths ...string) error {
	if err := dirs.Migrate(); err != nil {
		return err
	}
	var journal *log.Logger
	if cfg.LogFile {
		if err := os.MkdirAll(dirs.Logs, 0700); err != nil {
			return err
		}
		f, err := os.OpenFile(filepath.Join(dirs.Logs, "abchrome.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer f.Close()
		journal = log.New(f, "", log.LstdFlags)
	}
	var engine filters
	var manager *subscriptions.Manager
	if !cfg.Enabled || (!cfg.Network && !cfg.Cosmetic) {
		cfg.Subscriptions = nil
		cfg.CustomRules = nil
		paths = nil
	}
	if len(cfg.Subscriptions) > 0 {
		opts := subscriptions.Options{Custom: cfg.CustomRules, LegacyDir: filepath.Join(dirs.Root, "filters")}
		if cfg.Updates {
			opts.Interval = time.Duration(cfg.IntervalHours) * time.Hour
		}
		m, err := subscriptions.OpenWith(ctx, dirs.Cache, strings.Join(cfg.Subscriptions, ","), opts, paths...)
		if err != nil {
			return err
		}
		engine = m
		manager = m
		update, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); m.Run(update) }()
		defer func() { cancel(); <-done; m.Close() }()
	} else if len(paths) > 0 {
		local, err := filter.Load(paths...)
		if err != nil {
			return err
		}
		engine = local
		defer local.Close()
	}
	if engine == nil && len(cfg.CustomRules) > 0 {
		local, err := filter.Compile(cfg.CustomRules...)
		if err != nil {
			return err
		}
		defer local.Close()
		engine = local
	}
	return run(ctx, dirs.Profile, headless, func(c context.Context, version string) error {
		var stats *protection
		if control == nil && !cfg.Statistics {
			fmt.Println("Статистика отключена")
		}

		if engine != nil {
			var active filters = policy{engine, cfg}
			if control != nil {
				control.filters = active
				active = control
			}
			if cfg.Network {
				var err error
				stats, err = protectWithStats(c, active, cfg.Statistics)
				if err != nil {
					return fmt.Errorf("enable filtering: %w", err)
				}
				if cfg.Statistics {
					defer stats.latency.stop()
					defer func() {
						fmt.Println(stats)
						if control == nil {
							fmt.Println(stats.counts().LatencyText(true).Details)
						}
					}()
					if journal != nil {
						defer journal.Print(stats)
					}
				}
			}
			if cfg.Cosmetic {
				if err := watchStyles(c, active); err != nil {
					return fmt.Errorf("enable cosmetic filtering: %w", err)
				}
			}
			fmt.Printf("%s — сеть: %t, косметика: %t. Ctrl+C для выхода.\n", version, cfg.Network, cfg.Cosmetic)
		} else {
			fmt.Println(version, "— без фильтрации. Ctrl+C для выхода.")
		}
		if journal != nil {
			journal.Printf("start network=%t cosmetic=%t", engine != nil && cfg.Network, engine != nil && cfg.Cosmetic)
			defer journal.Print("stop")
		}
		if control != nil {
			var counts func() desktop.Counts
			if !cfg.Statistics {
				counts = func() desktop.Counts { return desktop.Counts{Disabled: true} }
			} else if stats != nil {
				counts = func() desktop.Counts {
					return *stats.counts()
				}
			}
			var update func(context.Context) error
			if manager != nil {
				update = manager.Update
			}
			control.Serve(ctx, c, chromedp.FromContext(c).Browser.LostConnection, engine != nil, counts, update)
			return nil
		}
		select {
		case <-ctx.Done():
		case <-c.Done():
		case <-chromedp.FromContext(c).Browser.LostConnection:
		}
		return nil
	})
}

// run holds the lock until the allocator has reaped the browser process.
func run(ctx context.Context, path string, headless bool, ready func(context.Context, string) error) error {
	exe, err := platform.FindChrome()
	if err != nil {
		return err
	}
	lock, err := platform.LockProfile(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	// Use chromedp's default pipe transport. Avoid automation flags that disable sync or extensions.
	opts := []chromedp.ExecAllocatorOption{chromedp.ExecPath(exe), chromedp.UserDataDir(path), chromedp.NoFirstRun, chromedp.NoDefaultBrowserCheck}
	opts = processOptions(opts)
	if headless {
		opts = append(opts, chromedp.Headless)
	}
	a, stop := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stop()
	c, cancel := chromedp.NewContext(a)
	defer cancel()
	// Signal cancellation must allow a graceful Browser.close before process teardown.
	startup, finish := context.WithTimeout(ctx, 35*time.Second)
	stopStartup := context.AfterFunc(startup, cancel)
	_, err = chromedp.Run(c, chromedp.Title())
	stopped := stopStartup()
	if !stopped {
		err = startup.Err()
	}
	finish()
	if err != nil {
		return err
	}
	defer func() {
		shutdown, done := context.WithTimeout(c, 5*time.Second)
		defer done()
		if c.Err() == nil {
			_ = chromedp.Cancel(shutdown)
		}
	}()
	query, done := context.WithTimeout(c, 5*time.Second)
	defer done()
	v, err := cdp.Call(query, chromedp.FromContext(c).Browser, browser.GetVersion, cdp.Empty{})
	if err != nil {
		return err
	}
	return ready(c, v.Product)
}

func (p *protection) counts() *desktop.Counts {
	l := p.latency.snapshot()
	return &desktop.Counts{Blocked: p.blocked.Load(), Allowed: p.allowed.Load(), Latency: &l}
}
