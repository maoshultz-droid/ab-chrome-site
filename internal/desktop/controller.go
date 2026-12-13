// Package desktop coordinates one managed browser session for native frontends.
package desktop

import (
	"context"
	"sync/atomic"
	"time"
)

type Command string

const (
	Pause  Command = "pause"
	Resume Command = "resume"
	Update Command = "update"
)

type State string

const (
	Active  State = "active"
	Paused  State = "paused"
	Off     State = "off"
	Updated State = "updated"
	Failed  State = "failed"
)

type Counts struct {
	Blocked, Allowed uint64
	Disabled         bool
	Latency          *Latency
}
type Event struct {
	State     State
	Counts    *Counts // nil when statistics are unavailable
	CanUpdate bool
}

// Controller receives commands until cancellation, browser exit or channel close.
// Emit runs serially on the session goroutine. Dispatch UI changes asynchronously.
type Controller struct {
	Commands <-chan Command
	Emit     func(Event)
	paused   atomic.Bool
}

func (m *Controller) Paused() bool { return m.paused.Load() }

// Serve binds the menu to available browser capabilities. Nil callbacks disable
// statistics or manual updates. Call once per controller.
func (m *Controller) Serve(ctx, browser context.Context, lost <-chan struct{}, enabled bool, counts func() Counts, update func(context.Context) error) {
	report := func() {
		e := Event{State: Active, CanUpdate: update != nil}
		if !enabled {
			e.State = Off
		} else if m.Paused() {
			e.State = Paused
		}
		if counts != nil {
			c := counts()
			e.Counts = &c
		}
		m.Emit(e)
	}
	report()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	updateCtx, cancel := context.WithCancel(ctx)
	var pending chan error
	defer func() {
		cancel()
		if pending != nil {
			<-pending
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-browser.Done():
			return
		case <-lost:
			return
		case <-ticker.C:
			report()
		case err := <-pending:
			pending = nil
			if err != nil {
				m.Emit(Event{State: Failed})
			} else {
				m.Emit(Event{State: Updated})
			}
		case cmd, ok := <-m.Commands:
			if !ok {
				return
			}
			switch cmd {
			case Pause:
				m.paused.Store(enabled)
			case Resume:
				m.paused.Store(false)
			case Update:
				if update != nil && pending == nil {
					pending = make(chan error, 1)
					go func(ch chan error) { ch <- update(updateCtx) }(pending)
				}
			default:
				continue
			}
			report()
		}
	}
}
