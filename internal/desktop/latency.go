package desktop

import (
	"fmt"
	"strings"
)

type Distribution struct{ MedianMS, P95MS float64 }
type LatencySummary struct {
	Samples             uint64
	Total, Queue, Rules Distribution
}
type Latency struct {
	Allowed, Blocked LatencySummary
	Errors, Timeouts uint64
}

type LatencyText struct{ Menu, Details string }

// LatencyText formats one session snapshot for every frontend, including the Swift helper.
func (c *Counts) LatencyText(ru bool) LatencyText {
	tr := func(en, russian string) string {
		if ru {
			return russian
		}
		return en
	}
	empty := tr("No data", "Нет данных")
	if c != nil && c.Disabled {
		off := tr("Statistics disabled", "Статистика отключена")
		return LatencyText{off, off}
	}
	title := tr("Latency", "Задержка")
	if c == nil || c.Latency == nil {
		return LatencyText{title + " · " + empty, empty}
	}
	ms := func(v float64) string {
		text := fmt.Sprintf("%.3f", v)
		if v < 0.001 {
			text = "<0.001"
		}
		if ru {
			return strings.Replace(text, ".", ",", 1) + " мс"
		}
		return text + " ms"
	}
	l := c.Latency
	median := empty
	if l.Allowed.Samples > 0 {
		median = ms(l.Allowed.Total.MedianMS)
	}
	var b strings.Builder
	group := func(name string, s LatencySummary) {
		fmt.Fprintf(&b, "%s · %d\n", name, s.Samples)
		if s.Samples == 0 {
			b.WriteString(empty + "\n\n")
			return
		}
		line := func(label string, d Distribution) {
			fmt.Fprintf(&b, "%s   %s   ·   p95  %s\n", label, ms(d.MedianMS), ms(d.P95MS))
		}
		line(tr("Total", "Всего"), s.Total)
		line(tr("Queue", "Очередь"), s.Queue)
		line(tr("Rules", "Правила"), s.Rules)
		b.WriteByte('\n')
	}
	group(tr("Allowed", "Разрешено"), l.Allowed)
	group(tr("Blocked", "Заблокировано"), l.Blocked)
	fmt.Fprintf(&b, tr("Errors %d · Timeouts %d", "Ошибки %d · Таймауты %d"), l.Errors, l.Timeouts)
	b.WriteString(tr("\n\nMedian first. 95% of samples fall at or below p95.\nTimes include Chrome communication. Requests overlap,\nso adding them does not give page load time.", "\n\nПервое число — медиана. В p95 укладывается 95% замеров.\nОбщее время включает обмен с Chrome. Запросы идут\nпараллельно, их сумма не даёт время загрузки страницы."))
	return LatencyText{title + " · " + median, b.String()}
}
