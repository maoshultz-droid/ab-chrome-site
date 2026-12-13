package appupdate

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"

	abchrome "github.com/maoshultz-droid/ab-chrome"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
)

func enabled(root string) bool {
	cfg, err := config.Load(root, false)
	return err == nil && !cfg.DisableAppUpdates
}

// Start runs independently of filter subscriptions. Call the returned function
// once after the user's normal Quit, after Chrome and the controller have stopped.
func Start(root string, portable bool, ready func(string)) func() error {
	return start(root, portable, ready, install)
}

func start(root string, portable bool, ready func(string), apply func(candidate, bool) error) func() error {
	ctx, cancel := context.WithCancel(context.Background())
	pending := make(chan *candidate, 1)
	dir := filepath.Join(root, "updates")
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if enabled(root) {
				c, err := check(ctx, dir, portable)
				if err == nil && c != nil {
					pending <- c
					if ready != nil {
						ready(c.Tag)
					}
					return
				}
			}
			select {
			case <-ctx.Done():
				pending <- nil
				return
			case <-ticker.C:
			}
		}
	}()
	return func() error {
		cancel()
		c := <-pending
		if c == nil || !enabled(root) {
			return nil
		}
		if err := c.verify(); err != nil {
			return err
		}
		return apply(*c, portable)
	}
}

func check(ctx context.Context, dir string, portable bool) (*candidate, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	tag := "v" + abchrome.Version()
	marker := filepath.Join(dir, "checked-"+tag)
	if info, err := os.Stat(marker); err == nil {
		if age := time.Since(info.ModTime()); age >= 0 && age < 24*time.Hour {
			return nil, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	c, err := download(ctx, dir, tag, runtime.GOOS, portable)
	if err == nil && c == nil {
		err = os.WriteFile(marker, nil, 0600)
	}
	return c, err
}
