package browser

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

type matcher interface {
	Blocked(target, source string, kind rules.RequestType) bool
}

type protection struct {
	latency                            *latencyStats
	engine                             matcher
	slots                              chan struct{}
	allowed, blocked, fallback, failed atomic.Uint64
}

func (p *protection) String() string {
	return fmt.Sprintf("Разрешено: %d, заблокировано: %d, сбоев фильтра: %d, ошибок CDP: %d", p.allowed.Load(), p.blocked.Load(), p.fallback.Load(), p.failed.Load())
}

// Enable Fetch on the browser session before the user opens any pages.
// Per-tab attachment would race the initial navigation of new targets.
func protect(ctx context.Context, engine matcher) (*protection, error) {
	return protectWithStats(ctx, engine, true)
}
func protectWithStats(ctx context.Context, engine matcher, count bool) (*protection, error) {
	p := &protection{engine: engine, slots: make(chan struct{}, 64)}
	if count {
		p.latency = new(latencyStats)
	}
	b := chromedp.FromContext(ctx).Browser
	err := chromedp.ListenBrowser(ctx, func(event any) {
		if e, ok := event.(*fetch.EventRequestPaused); ok {
			// CDP callbacks run synchronously on the reader. Never wait for a reply here.
			var start time.Time
			if p.latency != nil {
				start = time.Now()
			}
			go p.handle(ctx, b, e, start)
		}
	})
	if err != nil {
		return nil, err
	}
	setup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err = cdp.Call(setup, b, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{
		{URLPattern: "http://*"}, {URLPattern: "https://*"},
	}})
	return p, err
}

func header(h network.Headers, key string) string {
	for k, v := range h {
		if strings.EqualFold(k, key) {
			s, _ := v.(string)
			return s
		}
	}
	return ""
}

func resource(e *fetch.EventRequestPaused) rules.RequestType {
	switch e.ResourceType {
	case "Document":
		switch header(e.Request.Headers, "Sec-Fetch-Dest") {
		case "iframe", "frame":
			return rules.TypeSubdocument
		}
		return rules.TypeDocument
	case "Script":
		return rules.TypeScript
	case "Stylesheet":
		return rules.TypeStylesheet
	case "Image":
		return rules.TypeImage
	case "Font":
		return rules.TypeFont
	case "XHR", "Fetch":
		return rules.TypeXmlhttprequest
	case "Media":
		return rules.TypeMedia
	case "Ping":
		return rules.TypePing
	default:
		return rules.TypeOther
	}
}

// The browser callback already dispatched this request to a worker. Run
// the matcher there, scheduling another goroutine only on timeout.
func (p *protection) handle(ctx context.Context, b cdp.Session, e *fetch.EventRequestPaused, start time.Time) {
	const budget = 250 * time.Millisecond
	remaining := budget
	select {
	case p.slots <- struct{}{}:
	default:
		deadline := time.Now().Add(budget)
		wait, cancel := context.WithDeadline(ctx, deadline)
		select {
		case p.slots <- struct{}{}:
			cancel()
			remaining = time.Until(deadline)
		case <-wait.Done():
			cancel()
			p.respond(ctx, b, e, start, decision{err: wait.Err()})
			return
		}
	}
	timer := time.AfterFunc(remaining, func() {
		p.respond(ctx, b, e, start, decision{err: context.DeadlineExceeded})
	})
	d := p.match(e, start)
	<-p.slots
	// Stop determines which path owns the CDP reply. A late match must
	// never block a request that the timeout path has already resumed.
	if timer.Stop() {
		p.respond(ctx, b, e, start, d)
	}
}

func (p *protection) match(e *fetch.EventRequestPaused, start time.Time) (d decision) {
	defer func() {
		if recover() != nil {
			d = decision{err: errors.New("matcher panic")}
		}
	}()
	if p.latency != nil {
		d.queue = time.Since(start)
	}
	source := header(e.Request.Headers, "Referer")
	if source == "" {
		source = header(e.Request.Headers, "Origin")
	}
	kind := resource(e)
	var before time.Time
	if p.latency != nil {
		before = time.Now()
	}
	d.block = p.engine.Blocked(e.Request.URL, source, kind)
	if p.latency != nil {
		d.rules = time.Since(before)
	}
	return d
}

func (p *protection) respond(ctx context.Context, b cdp.Session, e *fetch.EventRequestPaused, start time.Time, d decision) {
	if d.err != nil && p.latency != nil {
		p.fallback.Add(1)
	}
	if d.block {
		cmd, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, err := cdp.Call(cmd, b, fetch.FailRequest, fetch.FailRequestParams{RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
		if err == nil {
			if p.latency != nil {
				p.latency.record(d, time.Since(start))
				p.blocked.Add(1)
			}
			return
		}
		if p.latency != nil {
			p.failed.Add(1)
		}
		// A recovery command still belongs to the same paused request.
		d.err = err
	}
	resume, done := context.WithTimeout(ctx, 2*time.Second)
	defer done()
	_, err := cdp.Call(resume, b, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
	if p.latency == nil {
		return
	}
	elapsed := time.Since(start)
	if err != nil {
		p.failed.Add(1)
		if d.err == nil || errors.Is(err, context.DeadlineExceeded) {
			d.err = err
		}
	} else {
		p.allowed.Add(1)
	}
	p.latency.record(d, elapsed)
}
