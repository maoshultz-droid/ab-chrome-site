package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestSessionLatency(t *testing.T) {
	var out strings.Builder
	c := &Counts{Allowed: 30, Blocked: 5, Latency: &Latency{
		Allowed: LatencySummary{Samples: 30, Total: Distribution{MedianMS: 0.427, P95MS: 1.215}, Rules: Distribution{MedianMS: 0.0004, P95MS: 0.002}},
		Blocked: LatencySummary{Samples: 5, Total: Distribution{MedianMS: 0.818, P95MS: 2.333}},
		Errors:  1, Timeouts: 2,
	}}
	if err := Pipe(t.Context(), strings.NewReader(""), &out, func(_ context.Context, controller *Controller) error {
		controller.Emit(Event{State: Active, Counts: c, CanUpdate: true})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	prefix := "AB active 5 30 true "
	if !strings.HasPrefix(out.String(), prefix) || strings.Count(out.String(), "\n") != 1 {
		t.Fatal(out.String())
	}
	var payload map[string]LatencyText
	if err := json.Unmarshal([]byte(strings.TrimPrefix(out.String(), prefix)), &payload); err != nil {
		t.Fatal(err)
	}
	for lang, ru := range map[string]bool{"en": false, "ru": true} {
		if payload[lang] != c.LatencyText(ru) {
			t.Fatal(lang, payload)
		}
	}
	if payload["ru"].Menu != "Задержка · 0,427 мс" || payload["en"].Menu != "Latency · 0.427 ms" {
		t.Fatal(payload)
	}
	for _, part := range []string{"Allowed · 30", "1.215 ms", "<0.001 ms", "Blocked · 5", "0.818 ms", "Errors 1 · Timeouts 2"} {
		if !strings.Contains(payload["en"].Details, part) {
			t.Fatal(part, payload)
		}
	}
	for _, empty := range []*Counts{nil, {}, {Latency: &Latency{}}} {
		if !strings.Contains(empty.LatencyText(true).Menu, "Нет данных") || strings.Contains(empty.LatencyText(false).Details, "0.000 ms") {
			t.Fatal(empty)
		}
	}
	c.Disabled = true
	if c.LatencyText(false).Details != "Statistics disabled" || c.LatencyText(true).Menu != "Статистика отключена" {
		t.Fatal(c)
	}
}
