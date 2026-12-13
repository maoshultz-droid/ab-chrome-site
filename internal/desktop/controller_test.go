package desktop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPipe(t *testing.T) {
	var out strings.Builder
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := Pipe(ctx, strings.NewReader("pause\nresume\n"), &out, func(ctx context.Context, c *Controller) error {
		c.Emit(Event{State: Off})
		c.Emit(Event{State: Updated})
		c.Emit(Event{State: Failed})
		c.Serve(ctx, ctx, nil, true, func() Counts { return Counts{Blocked: 42, Allowed: 108} }, nil)
		return nil
	})
	const want = "AB off - - false\nAB updated\nAB failed\nAB active 42 108 false\nAB paused 42 108 false\nAB active 42 108 false\n"
	if err != nil || ctx.Err() != nil || out.String() != want {
		t.Fatal(err, ctx.Err(), out.String())
	}
}

func TestUpdates(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	commands := make(chan Command, 4)
	events := make(chan Event, 16)
	c := Controller{Commands: commands, Emit: func(e Event) { events <- e }}
	results := make(chan error)
	done := make(chan struct{})
	calls := 0
	go func() {
		defer close(done)
		c.Serve(ctx, ctx, nil, true, nil, func(ctx context.Context) error {
			calls++
			select {
			case err := <-results:
				return err
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	expect := func(state State) {
		t.Helper()
		select {
		case e := <-events:
			if e.State != state || e.Counts != nil || (state == Active && !e.CanUpdate) {
				t.Fatal(e)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	expect(Active)
	for _, state := range []State{Updated, Failed, Paused} {
		commands <- Update
		commands <- Update
		expect(Active)
		expect(Active)
		if state == Paused {
			commands <- Pause
		} else {
			var err error
			if state == Failed {
				err = errors.New("offline")
			}
			select {
			case results <- err:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
		expect(state)
	}
	close(commands)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}
