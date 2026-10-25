package ui

import (
	"cmp"
	"crypto/tls"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rudeops/rudeping/internal/demo"
	"github.com/rudeops/rudeping/internal/i18n"
	"github.com/rudeops/rudeping/internal/probe"
	"github.com/rudeops/rudeping/internal/stats"
)

var Version string

const (
	SignatureURL  = "https://www.rudeops.com"
	refreshEvery  = 250 * time.Millisecond
	slowAfter     = time.Second
	minSlowSample = 20
)

const demoBacklog = 150

type Options struct {
	Target   string
	Interval time.Duration
	Count    int
	Demo     bool
	Follow   bool
	Insecure bool
	Probe    func(seq int) probe.Result
	OnResult func(probe.Result)
	Stats    *stats.Stats
}

type core struct {
	opts    Options
	paused  bool
	due     bool
	probing bool
	probeAt time.Time
	start   time.Time
	now     time.Time
	stats   *stats.Stats
}

func newCore(opts Options, now time.Time) *core {
	c := &core{opts: opts, now: now, start: now, stats: opts.Stats}
	if c.stats == nil {
		c.stats = stats.New()
	}
	if opts.Demo {
		if c.opts.Target == "" {
			c.opts.Target = demo.Target
		}
		d := demo.New(now)
		if c.opts.Probe == nil {
			c.opts.Probe = d.Probe
		}
		c.start = now.Add(-demoBacklog * opts.Interval)
		for seq := 1; seq <= demoBacklog; seq++ {
			r := d.Result(seq, now.Add(time.Duration(seq-demoBacklog-1)*opts.Interval))
			c.stats.Add(r)
			if opts.OnResult != nil {
				opts.OnResult(r)
			}
		}
	}
	return c
}

func (c *core) done() bool { return c.opts.Count > 0 && c.stats.Sent >= c.opts.Count }

func (c *core) inFlight() (seq int, elapsed time.Duration, shown bool) {
	if !c.probing {
		return 0, 0, false
	}
	elapsed = c.now.Sub(c.probeAt)
	return c.stats.Sent + 1, elapsed, elapsed >= slowAfter || c.stats.Sent == 0
}

type latencyInfo struct {
	value   string
	failed  bool
	slow    bool
	details [2][]string
}

func (c *core) latency() latencyInfo {
	t := i18n.T
	info := latencyInfo{value: "-"}
	sum, ok := c.stats.Summary()
	if last, found := c.stats.Last(); found {
		if last.Err != nil {
			info.failed = true
		} else {
			info.value = strconv.Itoa(int(math.Round(millis(last.Total))))
			info.slow = ok && sum.Count >= minSlowSample && last.Total > sum.P95
		}
	}
	if !ok {
		info.details[0] = []string{t.Waiting}
		if c.stats.Sent > 0 {
			info.details[0] = []string{t.NoAnswer}
		}
		return info
	}
	info.details = [2][]string{
		{t.Avg + " " + formatMs(sum.Avg), t.P95 + " " + formatMs(sum.P95)},
		{t.Min + " " + formatMs(sum.Min), t.Max + " " + formatMs(sum.Max), t.Jitter + " " + formatMs(sum.Jitter)},
	}
	return info
}

type availInfo struct {
	pct   float64
	ok    bool
	tally []stats.Count
}

func (c *core) availability() availInfo {
	pct, ok := c.stats.Availability()
	return availInfo{pct, ok, c.stats.Tally()}
}

func (a availInfo) value() string {
	if !a.ok {
		return "-"
	}
	return strconv.Itoa(int(math.Floor(a.pct)))
}

type headerEntry struct {
	name, value string
	changed     bool
}

func (c *core) headerEntries() []headerEntry {
	r, ok := c.stats.LastAnswered()
	if !ok {
		return nil
	}
	var out []headerEntry
	for k, vs := range r.Header {
		if strings.EqualFold(k, "Set-Cookie") {
			vs = maskCookies(vs)
		}
		out = append(out, headerEntry{strings.ToLower(k), strings.Join(vs, ", "), c.stats.Changed[k]})
	}
	slices.SortFunc(out, func(a, b headerEntry) int { return cmp.Compare(a.name, b.name) })
	return out
}

func maskCookies(vs []string) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		name, _, _ := strings.Cut(v, "=")
		out[i] = name + "=…"
	}
	return out
}

func errorText(err error) string {
	if k := probe.Classify(err); k != probe.ErrOther {
		return i18n.T.Errors[k]
	}
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err.Error()
	}
	return err.Error()
}

func outcomeLabel(o stats.Outcome) string {
	if o.Status == 0 {
		return i18n.T.ErrorsShort[o.Kind]
	}
	return strconv.Itoa(o.Status)
}

func statusText(code int) string {
	return strings.TrimSpace(strconv.Itoa(code) + " " + http.StatusText(code))
}

func sizeText(r probe.Result) string {
	if r.Size == 0 {
		return ""
	}
	size := formatBytes(r.Size)
	if enc := r.Header.Get("Content-Encoding"); enc != "" {
		size += " " + enc
	}
	return size
}

func tlsSummary(info *probe.TLSInfo) (version, rest string) {
	var parts []string
	if info.Curve != 0 {
		parts = append(parts, info.Curve.String())
	}
	if info.Cipher != 0 {
		parts = append(parts, strings.TrimPrefix(tls.CipherSuiteName(info.Cipher), "TLS_"))
	}
	return tls.VersionName(info.Version), strings.Join(parts, " · ")
}

func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func decimal(v float64, prec int) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', prec, 64), ".", i18n.T.Decimal, 1)
}

func describe(r probe.Result) string {
	return strings.Join(slices.DeleteFunc([]string{r.ShortProto(), sizeText(r)}, func(s string) bool { return s == "" }), " · ")
}

func formatMs(d time.Duration) string {
	if ms := millis(d); ms < 10 {
		return decimal(ms, 1)
	}
	return strconv.Itoa(int(math.Round(millis(d))))
}

func formatSeconds(d time.Duration) string {
	s := strings.TrimSuffix(strings.TrimRight(decimal(d.Seconds(), 1), "0"), i18n.T.Decimal)
	return fmt.Sprintf(i18n.T.Seconds, s)
}

func formatTenths(d time.Duration) string {
	return fmt.Sprintf(i18n.T.Seconds, decimal(math.Floor(d.Seconds()*10)/10, 1))
}

func formatTook(d time.Duration) string {
	if d < time.Second {
		return formatMs(d) + " " + i18n.T.Ms
	}
	return formatSeconds(d)
}

func formatElapsed(d time.Duration) string {
	t := i18n.T
	s := max(0, int(d.Seconds()))
	switch {
	case s < 60:
		return fmt.Sprintf(t.Seconds, strconv.Itoa(s))
	case s < 3600:
		return fmt.Sprintf(t.ElapsedMinutes, s/60, s%60)
	case s < 86400:
		return fmt.Sprintf(t.ElapsedHours, s/3600, s%3600/60)
	}
	return fmt.Sprintf(t.ElapsedDays, s/86400, s%86400/3600)
}

func formatBytes(n int64) string {
	units := i18n.T.Bytes
	v, i := float64(n), 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1000
		i++
	}
	if i == 0 {
		return strconv.FormatInt(n, 10) + " " + units[0]
	}
	if v >= 100 {
		return decimal(v, 0) + " " + units[i]
	}
	return decimal(v, 1) + " " + units[i]
}

func formatSpan(d time.Duration) string {
	if d >= 24*time.Hour {
		return fmt.Sprintf(i18n.T.SpanDays, int(d.Hours()/24))
	}
	return fmt.Sprintf(i18n.T.SpanHours, max(0, int(d.Hours())))
}
