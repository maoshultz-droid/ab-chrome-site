package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/maoshultz-droid/ab-chrome/internal/appupdate"
	"github.com/maoshultz-droid/ab-chrome/internal/browser"
	"github.com/maoshultz-droid/ab-chrome/internal/config"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
	"github.com/maoshultz-droid/ab-chrome/internal/filter"
)

func main() {
	updater := flag.Bool("app-updater", false, "serve the macOS update controller")
	menu := flag.Bool("menu", false, "run under the macOS controller")
	settings := flag.Bool("settings", false, "print effective config as JSON")
	save := flag.Bool("save-settings", false, "validate and save settings JSON from stdin")
	validate := flag.Bool("validate", false, "validate settings JSON on stdin")
	configured := flag.Bool("configured", false, "launch with config.json")
	reset := flag.Bool("reset-config", false, "back up and reset config.json")
	selection := flag.String("subscriptions", "", "default or comma-separated easylist,easyprivacy,ruadlist,cookie,annoyance")
	launch := flag.Bool("browser", false, "launch isolated Chrome with optional filter lists")
	target := flag.String("url", "", "HTTP(S) resource URL")
	source := flag.String("source", "", "HTTP(S) page URL")
	kind := flag.String("type", "script", "script, image or other")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "abchrome -browser [-subscriptions default] [LIST.txt ...]")
		fmt.Fprintln(os.Stderr, "abchrome -url URL -source PAGE [-type TYPE] LIST.txt [LIST.txt ...]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *updater {
		dirs, err := config.Locations()
		if runtime.GOOS != "darwin" || err != nil || flag.NFlag() != 1 || flag.NArg() != 0 {
			os.Exit(2)
		}
		finish := appupdate.Start(dirs.Root, false, func(tag string) { fmt.Println(tag) })
		in := bufio.NewScanner(os.Stdin)
		if in.Scan() && in.Text() == "apply" && finish() != nil {
			os.Exit(1)
		}
		return
	}
	cfg := config.Default()
	cfg.Subscriptions = nil
	if *selection != "" {
		cfg.Subscriptions = strings.Split(*selection, ",")
	}
	if *validate || *save {
		if flag.NFlag() != 1 || flag.NArg() != 0 {
			flag.Usage()
			os.Exit(2)
		}
		data, err := io.ReadAll(os.Stdin)
		if err == nil && *save {
			var dirs config.Paths
			dirs, err = config.Locations()
			if err == nil {
				err = config.Save(dirs.Root, data)
			}
		} else if err == nil {
			_, err = config.Parse(data)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *configured || *reset || *settings || *menu {
		if flag.NFlag() != 1 || flag.NArg() != 0 {
			flag.Usage()
			os.Exit(2)
		}
		dirs, err := config.Locations()
		if err == nil {
			cfg, err = config.Load(dirs.Root, *reset)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if *settings {
			if err = json.NewEncoder(os.Stdout).Encode(cfg); err != nil {
				os.Exit(1)
			}
			return
		}
		fmt.Println("Настройки:", filepath.Join(dirs.Root, "config.json"))
		if *reset {
			return
		}
	}
	if *launch || *configured || *menu {
		if *target != "" || *source != "" || *kind != "script" {
			flag.Usage()
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		var err error
		if *menu {
			err = desktop.Pipe(ctx, os.Stdin, os.Stdout, func(ctx context.Context, c *desktop.Controller) error { return browser.Managed(ctx, cfg, c) })
		} else {
			err = browser.Launch(ctx, cfg, flag.Args()...)
		}
		stop()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	k, ok := map[string]rules.RequestType{"script": rules.TypeScript, "image": rules.TypeImage, "other": rules.TypeOther}[*kind]
	if *selection != "" || !ok || !validURL(*target) || !validURL(*source) || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	engine, err := filter.Load(flag.Args()...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer engine.Close()
	if engine.Blocked(*target, *source, k) {
		fmt.Println("BLOCK")
	} else {
		fmt.Println("ALLOW")
	}
}

func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http")
}
