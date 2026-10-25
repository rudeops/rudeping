package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rudeops/rudeping/internal/i18n"
)

func Summary(final tea.Model) string {
	m, ok := final.(model)
	if !ok {
		return ""
	}
	return m.summary(time.Now())
}

func (c *core) summary(now time.Time) string {
	t := i18n.T
	st := c.stats
	ok := st.Sent - st.Failed
	failed := "0" + t.Percent
	if pct, has := st.Availability(); has {
		failed = strings.TrimSuffix(strings.TrimRight(decimal(100-pct, 1), "0"), t.Decimal) + t.Percent
	}
	var b strings.Builder
	fmt.Fprintf(&b, t.StatsHead+"\n", c.opts.Target)
	b.WriteString(strings.Join([]string{
		fmt.Sprintf(t.Pick(st.Sent, t.Sent), st.Sent),
		fmt.Sprintf(t.Pick(ok, t.Succeeded), ok),
		fmt.Sprintf(t.FailedPct, failed),
		fmt.Sprintf(t.Took, formatElapsed(now.Sub(c.start))),
	}, ", ") + "\n")
	if sum, has := st.Summary(); has {
		fmt.Fprintf(&b, t.Times+"\n", formatMs(sum.Min), formatMs(sum.Avg), formatMs(sum.Max), formatMs(sum.P95), formatMs(sum.Jitter))
	}
	return b.String()
}
