package browser

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/css"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

type styler interface{ Styles(string) string }

// Observe both existing and newly created tabs. A separate session lets us
// detach without closing user tabs when the controller stops.
func watchStyles(ctx context.Context, engine styler) error {
	var active sync.Map
	root := chromedp.FromContext(ctx).Target
	attach := func(info *target.Info) {
		if info.Type != "page" && info.Type != "iframe" {
			return
		}
		id := info.TargetID
		if _, loaded := active.LoadOrStore(id, true); loaded {
			return
		}
		go func() {
			defer active.Delete(id)
			// Reuse the first tab's existing CDP session and DOM tracker.
			tab := ctx
			if root == nil || root.TargetID != id {
				var stop context.CancelFunc
				tab, stop = chromedp.NewContext(ctx, chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
				defer stop()
			}
			if err := styleTab(tab, engine); err != nil && ctx.Err() == nil {
				log.Print("Не удалось подключить стили к вкладке")
			}
		}()
	}
	if err := chromedp.ListenBrowser(ctx, func(event any) {
		if e, ok := event.(*target.EventTargetCreated); ok {
			attach(e.TargetInfo)
		}
	}); err != nil {
		return err
	}
	tabs, err := chromedp.Targets(ctx)
	if err != nil {
		return err
	}
	for _, info := range tabs {
		attach(info)
	}
	return nil
}

func styleTab(ctx context.Context, engine styler) error {
	// Coalesce navigation bursts. The browser applies styles automatically to
	// later DOM mutations, including SPA content, without polling the page.
	changed := make(chan struct{}, 1)
	signal := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	if err := chromedp.Listen(ctx, func(event any) {
		switch event.(type) {
		case *page.EventFrameNavigated, *page.EventLoadEventFired, *page.EventFrameDetached:
			signal()
		}
	}); err != nil {
		return err
	}
	detached, err := chromedp.Detached(ctx)
	if err != nil {
		return err
	}
	signal()
	applied := map[cdp.FrameID]cdp.LoaderID{}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-detached:
			return nil
		case <-changed:
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		t := chromedp.FromContext(ctx).Target
		res, err := cdp.Call(c, t, page.GetFrameTree, cdp.Empty{})
		if err == nil && res.FrameTree != nil {
			next := map[cdp.FrameID]cdp.LoaderID{}
			var visit func(*page.FrameTree)
			visit = func(tree *page.FrameTree) {
				f := tree.Frame
				if id, ok := applied[f.ID]; ok && id == f.LoaderID || applyStyle(c, t, f, engine) {
					next[f.ID] = f.LoaderID
				}
				for _, child := range tree.ChildFrames {
					visit(child)
				}
			}
			visit(res.FrameTree)
			applied = next
		}
		cancel()
	}
}

func applyStyle(ctx context.Context, t *chromedp.Target, f *cdp.Frame, engine styler) bool {
	text := engine.Styles(f.URL)
	if text == "" {
		return true
	}
	force := true
	sheet, err := cdp.Call(ctx, t, css.CreateStyleSheet, css.CreateStyleSheetParams{FrameID: f.ID, Force: &force})
	if err != nil {
		return false
	}
	_, err = cdp.Call(ctx, t, css.SetStyleSheetText, css.SetStyleSheetTextParams{StyleSheetID: sheet.StyleSheetID, Text: text})
	return err == nil
}
