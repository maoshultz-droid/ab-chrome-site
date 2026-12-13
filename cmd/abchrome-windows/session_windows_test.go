//go:build integration

package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/lxn/win"
	"github.com/maoshultz-droid/ab-chrome/internal/desktop"
)

func TestWindowSession(t *testing.T) {
	a := testWindow(t, false)
	for i := 6; i < 11; i++ {
		a.check(i, false)
	}
	a.set(rulesID, "||ads.example.org^")
	if err := a.store(); err != nil {
		t.Fatal(err)
	}
	win.SendMessage(a.controls[startID], win.BM_CLICK, 0, 0)
	want := []desktop.State{desktop.Active, desktop.Paused, desktop.Active}
	var failure error
	step := 0
	done := make(chan struct{})
	defer close(done)
	// Keep assertions and commands on the owner thread.
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		deadline := time.Now().Add(50 * time.Second)
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				a.post(func() {
					if a.quitting {
						return
					}
					if time.Now().After(deadline) || a.stop == nil {
						failure = fmt.Errorf("step %d: %s %s", step, a.state, a.text(noticeID))
						a.command(quitID)
						return
					}
					if a.state == want[step] {
						step++
						if step == len(want) {
							a.command(quitID)
						} else {
							win.SendMessage(a.controls[pauseID], win.BM_CLICK, 0, 0)
						}
					}
				})
			}
		}
	}()
	if err := a.loop(); err != nil {
		t.Fatal(err)
	}
	if failure != nil || step != len(want) || a.stop != nil {
		t.Fatal(step, failure)
	}
}
