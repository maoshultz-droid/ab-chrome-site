package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
)

// Pipe adapts the SwiftUI helper's line protocol. EOF cancels even during startup.
// The helper owns the input pipe for the lifetime of its process.
func Pipe(ctx context.Context, in io.Reader, out io.Writer, run func(context.Context, *Controller) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	commands := make(chan Command)
	go func() {
		defer cancel()
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			select {
			case commands <- Command(scanner.Text()):
			case <-ctx.Done():
				return
			}
		}
	}()
	return run(ctx, &Controller{Commands: commands, Emit: func(e Event) {
		if e.State == Updated || e.State == Failed {
			fmt.Fprintln(out, "AB", e.State)
			return
		}
		counts := "- -"
		if e.Counts != nil && !e.Counts.Disabled {
			counts = fmt.Sprintf("%d %d", e.Counts.Blocked, e.Counts.Allowed)
		}
		if e.Counts != nil && (e.Counts.Latency != nil || e.Counts.Disabled) {
			payload, _ := json.Marshal(map[string]LatencyText{"ru": e.Counts.LatencyText(true), "en": e.Counts.LatencyText(false)})
			fmt.Fprintln(out, "AB", e.State, counts, e.CanUpdate, string(payload))
			return
		}
		fmt.Fprintln(out, "AB", e.State, counts, e.CanUpdate)
	}})
}
