package ui

import (
	"cmp"
	"crypto/tls"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/rudeops/rudeping/internal/i18n"
	"github.com/rudeops/rudeping/internal/probe"
	"github.com/rudeops/rudeping/internal/stats"
)

func phaseStyle(p probe.Phase) lipgloss.Style {
	switch p {
	case probe.Redirect:
		return dimStyle
	case probe.DNS:
		return lightBlueStyle
	case probe.Connect:
		return blueStyle
	case probe.Handshake:
		return deepBlueStyle
	case probe.Wait:
		return yellowStyle
	}
	return greyStyle
}

func familyStyle(p probe.Phase) lipgloss.Style {
	switch p {
	case probe.DNS, probe.Connect, probe.Handshake:
		return blueStyle
	}
	return phaseStyle(p)
}

func statusStyle(code int) lipgloss.Style {
	switch {
	case code >= 500:
		return redStyle
	case code >= 400:
		return orangeStyle
	}
	return hiStyle
}

func outcomeStyle(o stats.Outcome) lipgloss.Style {
	if o.Status == 0 {
		return redStyle
	}
	return statusStyle(o.Status)
}

func (m model) headerLines(w int) []string {
	out := []string{m.titleLine(w)}
	if m.opts.Insecure {
		out = append(out, line(w, seg{i18n.T.Insecure, redStyle}))
	}
	return out
}

func (m model) titleLine(w int) string {
	title := boldStyle.Render("rudeping")
	status := m.titleItems()
	target := len([]rune(m.opts.Target))
	if Version != "" && lipgloss.Width(title)+1+len(Version)+2+target+2+itemsWidth(status) <= w {
		title += " " + greyStyle.Render(Version)
	}
	avail := w - lipgloss.Width(title) - 2
	right := fitItems(status, avail-14)
	if right == "" {
		return title + "  " + hiStyle.Render(truncate(m.opts.Target, avail))
	}
	return justify(title+"  "+hiStyle.Render(truncate(m.opts.Target, avail-lipgloss.Width(right)-2)), right, w)
}

func (m model) titleItems() [][]seg {
	t := i18n.T
	var out [][]seg
	switch {
	case m.done():
		out = append(out, []seg{{t.Done, dimStyle}})
	case m.paused:
		out = append(out, []seg{{t.Paused, yellowStyle}})
	case m.opts.Demo:
		out = append(out, []seg{{t.Demo, dimStyle}})
	}
	if seq, elapsed, shown := m.inFlight(); shown {
		out = append(out, []seg{{fmt.Sprintf(t.InFlight, seq, formatTenths(elapsed)), yellowStyle}})
	} else {
		out = append(out, []seg{{fmt.Sprintf(t.Probe, m.stats.Sent), dimStyle}})
	}
	return append(out, []seg{{fmt.Sprintf(t.Since, formatElapsed(m.now.Sub(m.start))), dimStyle}})
}

func latencyStyle(l latencyInfo) lipgloss.Style {
	switch {
	case l.failed:
		return redStyle
	case l.slow:
		return orangeStyle
	}
	return hiStyle
}

func (m model) heroLines(w int, big bool) []string {
	t := i18n.T
	half := (w - 4) / 2
	lat, av := m.latency(), m.availability()
	latDigits, avDigits := bigNumber(lat.value), bigNumber(av.value())
	if big && lipgloss.Width(latDigits[0])+len(t.Ms)+1 <= half && lipgloss.Width(avDigits[0])+2 <= w-4-half {
		left := append(digitLines(latDigits, latencyStyle(lat), " "+t.Ms, lat.value), m.latencyInfo(half)...)
		right := append(digitLines(avDigits, hiStyle, " %", av.value()), availLines(av, w-4-half)...)
		return join(half, 4, left, right)
	}
	if half < 30 {
		return append(m.latencyCompact(w), availCompact(av, w)...)
	}
	return join(half, 4, m.latencyCompact(half), availCompact(av, w-4-half))
}

func digitLines(d [3]string, st lipgloss.Style, u, value string) []string {
	return []string{st.Render(d[0]), st.Render(d[1]) + unit(value, u), st.Render(d[2])}
}

func unit(value, u string) string {
	if value == "-" {
		return strings.Repeat(" ", len(u))
	}
	return greyStyle.Render(u)
}

func stat(name string, d time.Duration) []seg {
	return []seg{{name + " ", dimStyle}, {formatMs(d), hiStyle}}
}

func (m model) waitingText() string {
	if m.stats.Sent > 0 {
		return i18n.T.NoAnswer
	}
	return i18n.T.Waiting
}

func (m model) latencyInfo(w int) []string {
	t := i18n.T
	if n, d, last := m.outage(); n > 0 {
		return []string{
			line(w, seg{t.Down, redStyle.Bold(true)}),
			line(w, seg{outcomeText(last), redStyle}),
			line(w, seg{downSince(n, d), greyStyle}),
		}
	}
	sum, ok := m.stats.Summary()
	if !ok {
		return []string{labelStyle.Render(t.Latency), line(w, seg{m.waitingText(), dimStyle})}
	}
	return []string{
		labelStyle.Render(t.Latency),
		fitItems([][]seg{stat(t.Avg, sum.Avg), stat(t.P95, sum.P95), stat(t.Jitter, sum.Jitter)}, w),
		fitItems([][]seg{stat(t.Min, sum.Min), stat(t.Max, sum.Max)}, w),
	}
}

func (m model) latencyCompact(w int) []string {
	t := i18n.T
	lat := m.latency()
	value := latencyStyle(lat).Bold(true).Render(lat.value) + unit(lat.value, " "+t.Ms)
	if n, d, last := m.outage(); n > 0 {
		return []string{
			spread(redStyle.Bold(true).Render(t.Down), value, w),
			line(w, seg{outcomeText(last), redStyle}, seg{" · " + downSince(n, d), greyStyle}),
		}
	}
	second := line(w, seg{m.waitingText(), dimStyle})
	if sum, ok := m.stats.Summary(); ok {
		second = fitItems([][]seg{stat(t.Avg, sum.Avg), stat(t.P95, sum.P95), stat(t.Min, sum.Min), stat(t.Max, sum.Max), stat(t.Jitter, sum.Jitter)}, w)
	}
	return []string{spread(labelStyle.Render(t.Latency), value, w), second}
}

func outcomeText(r probe.Result) string {
	if r.Err != nil {
		return errorText(r.Err)
	}
	return statusText(r.Status)
}

func downSince(n int, d time.Duration) string {
	t := i18n.T
	return fmt.Sprintf(t.DownSince, formatElapsed(d), fmt.Sprintf(t.Pick(n, t.Failures), n))
}

func availLines(a availInfo, w int) []string {
	out := []string{labelStyle.Render(i18n.T.Availability)}
	if !a.ok {
		return out
	}
	return append(out, fitItems(tallyItems(a.tally), w), availBar(a, min(w, 36)))
}

func availCompact(a availInfo, w int) []string {
	value := boldStyle.Render(a.value()) + unit(a.value(), " %")
	return []string{spread(labelStyle.Render(i18n.T.Availability), value, w), fitItems(tallyItems(a.tally), w)}
}

func tallyItems(tally []stats.Count) [][]seg {
	var out [][]seg
	for _, c := range tally {
		out = append(out, []seg{{outcomeLabel(c.Outcome), outcomeStyle(c.Outcome)}, {" ×" + strconv.Itoa(c.N), dimStyle}})
	}
	return out
}

func availBar(a availInfo, w int) string {
	if !a.ok {
		return trackStyle.Render(strings.Repeat("─", w))
	}
	bad := min(w, int(math.Ceil((100-a.pct)/100*float64(w))))
	return yellowStyle.Render(strings.Repeat("━", w-bad)) + redStyle.Render(strings.Repeat("━", bad))
}

var bigGlyphs = map[rune][3]string{
	'0': {"█▀█", "█ █", "▀▀▀"},
	'1': {"▀█ ", " █ ", "▀▀▀"},
	'2': {"▀▀█", "█▀▀", "▀▀▀"},
	'3': {"▀▀█", " ▀█", "▀▀▀"},
	'4': {"█ █", "▀▀█", "  ▀"},
	'5': {"█▀▀", "▀▀█", "▀▀▀"},
	'6': {"█▀▀", "█▀█", "▀▀▀"},
	'7': {"▀▀█", "  █", "  ▀"},
	'8': {"█▀█", "█▀█", "▀▀▀"},
	'9': {"█▀█", "▀▀█", "▀▀▀"},
	'-': {"   ", "▀▀▀", "   "},
}

func bigNumber(s string) [3]string {
	var rows [3]string
	for i, r := range s {
		g := bigGlyphs[r]
		for row := range rows {
			if i > 0 {
				rows[row] += " "
			}
			rows[row] += g[row]
		}
	}
	return rows
}

type phaseSpan struct {
	phase probe.Phase
	d     time.Duration
}

func spans(r probe.Result) ([]phaseSpan, time.Duration) {
	var out []phaseSpan
	var total time.Duration
	for p, d := range r.Phases {
		if d > 0 {
			out = append(out, phaseSpan{probe.Phase(p), d})
			total += d
		}
	}
	return out, total
}

func (m model) stepLines(w, mode int) []string {
	r, ok := m.stats.LastAnswered()
	if mode == 0 || !ok {
		return nil
	}
	ps, total := spans(r)
	if len(ps) == 0 {
		return nil
	}
	t := i18n.T
	right := hiStyle.Render(formatMs(r.Total)) + greyStyle.Render(" "+t.Ms)
	if r.Reused {
		right = dimStyle.Render(t.Reused+"   ·   ") + right
	}
	head := spread(labelStyle.Render(t.Steps), right, w)
	if mode == 2 {
		if rows := waterfall(ps, total, w); rows != nil {
			return append([]string{head}, rows...)
		}
	}
	return append([]string{head}, phaseBar(ps, w)...)
}

func waterfall(ps []phaseSpan, total time.Duration, w int) []string {
	t := i18n.T
	nameW, valW := 0, 0
	for _, s := range ps {
		nameW = max(nameW, len([]rune(t.Phases[s.phase])))
		valW = max(valW, len(formatMs(s.d)))
	}
	area := w - nameW - 2 - valW - len(t.Ms) - 1 - 3
	if area < 10 {
		return nil
	}
	at := func(d time.Duration) int { return int(float64(d)/float64(total)*float64(area) + 0.5) }
	var out []string
	var cum time.Duration
	for _, s := range ps {
		start := min(at(cum), area-1)
		end := min(max(at(cum+s.d), start+1), area)
		cum += s.d
		out = append(out, greyStyle.Render(pad(t.Phases[s.phase], nameW))+"  "+hiStyle.Render(lpad(formatMs(s.d), valW))+greyStyle.Render(" "+t.Ms)+"   "+strings.Repeat(" ", start)+phaseStyle(s.phase).Render(strings.Repeat("━", end-start)))
	}
	return out
}

func phaseLabel(s phaseSpan) (string, int) {
	t := i18n.T
	name, v := t.Phases[s.phase], formatMs(s.d)
	return phaseStyle(s.phase).Render(name) + " " + hiStyle.Render(v) + greyStyle.Render(" "+t.Ms), len([]rune(name)) + 1 + len(v) + 1 + len(t.Ms)
}

func phaseBar(ps []phaseSpan, w int) []string {
	values := make([]float64, len(ps))
	for i, s := range ps {
		values[i] = float64(s.d)
	}
	var parts []string
	starts := make([]int, len(ps))
	x := 0
	for i, n := range allocate(values, w-len(ps)+1) {
		starts[i] = x
		parts = append(parts, phaseStyle(ps[i].phase).Render(strings.Repeat("━", n)))
		x += n + 1
	}
	out := []string{strings.Join(parts, " ")}
	if labels := placeLabels(ps, starts, w); labels != "" {
		return append(out, labels)
	}
	var texts []string
	for _, s := range ps {
		text, _ := phaseLabel(s)
		texts = append(texts, text)
	}
	return append(out, flow(texts, "  ", w)...)
}

func placeLabels(ps []phaseSpan, starts []int, w int) string {
	n := len(ps)
	texts, widths, pos := make([]string, n), make([]int, n), make([]int, n)
	total := -2
	for i, s := range ps {
		texts[i], widths[i] = phaseLabel(s)
		total += widths[i] + 2
	}
	if total > w {
		return ""
	}
	for i := range ps {
		pos[i] = starts[i]
		if i > 0 {
			pos[i] = max(pos[i], pos[i-1]+widths[i-1]+2)
		}
	}
	limit := w
	for i := n - 1; i >= 0; i-- {
		pos[i] = min(pos[i], limit-widths[i])
		limit = pos[i] - 2
	}
	var b strings.Builder
	end := 0
	for i := range ps {
		b.WriteString(strings.Repeat(" ", pos[i]-end) + texts[i])
		end = pos[i] + widths[i]
	}
	return b.String()
}

func allocate(values []float64, w int) []int {
	out := make([]int, len(values))
	total := 0.0
	for _, v := range values {
		total += v
	}
	free := max(0, w-len(values))
	type remainder struct {
		i int
		r float64
	}
	var rems []remainder
	used := 0
	for i, v := range values {
		exact := v / total * float64(free)
		out[i] = 1 + int(exact)
		used += int(exact)
		rems = append(rems, remainder{i, exact - math.Floor(exact)})
	}
	slices.SortStableFunc(rems, func(a, b remainder) int { return cmp.Compare(b.r, a.r) })
	for k := range free - used {
		out[rems[k].i]++
	}
	return out
}

func (m model) historyLines(w, rows int) []string {
	recent := m.stats.Recent
	if len(recent) == 0 || rows < 1 {
		return nil
	}
	t := i18n.T
	shown := recent[max(0, len(recent)-w):]
	var peak time.Duration
	for _, r := range shown {
		if r.Err == nil {
			peak = max(peak, r.Total)
		}
	}
	head := labelStyle.Render(fmt.Sprintf(t.Pick(len(shown), t.History), len(shown)))
	if peak > 0 {
		head = spread(head, greyStyle.Render(t.Max+" "+formatMs(peak)+" "+t.Ms), w)
	} else {
		rows = 1
	}
	lines := make([]strings.Builder, rows)
	for i := range w {
		cells := probeColumn(probe.Result{}, 0, rows)
		if j := i - (w - len(shown)); j >= 0 {
			cells = probeColumn(shown[j], peak, rows)
		}
		for r, c := range cells {
			lines[r].WriteString(c)
		}
	}
	out := []string{head}
	for r := range lines {
		out = append(out, lines[r].String())
	}
	return out
}

var levels = []rune("▁▂▃▄▅▆▇█")

func probeColumn(r probe.Result, peak time.Duration, rows int) []string {
	out := make([]string, rows)
	for i := range out {
		out[i] = " "
	}
	if r.Err != nil {
		out[rows-1] = redStyle.Render("×")
		return out
	}
	top := 0
	if peak > 0 && r.Total > 0 {
		top = int(float64(r.Total)/float64(peak)*float64(rows*8-1)+0.5) + 1
	}
	if top == 0 {
		out[rows-1] = trackStyle.Render("▁")
		return out
	}
	var sum time.Duration
	for _, d := range r.Phases {
		sum += d
	}
	var bounds [probe.NumPhases]float64
	var cum time.Duration
	for p, d := range r.Phases {
		cum += d
		bounds[p] = float64(cum) / float64(max(1, sum)) * float64(top)
	}
	for row := range rows {
		lo := (rows - 1 - row) * 8
		fill := min(8, top-lo)
		if fill <= 0 {
			continue
		}
		st := familyStyle(dominant(bounds, float64(lo), float64(lo+fill)))
		if r.Status >= 400 {
			st = statusStyle(r.Status)
		}
		out[row] = st.Render(string(levels[fill-1]))
	}
	return out
}

func dominant(bounds [probe.NumPhases]float64, lo, hi float64) probe.Phase {
	best, most, prev := probe.Wait, -1.0, 0.0
	for p, b := range bounds {
		if overlap := min(hi, b) - max(lo, prev); overlap > most {
			best, most = probe.Phase(p), overlap
		}
		prev = b
	}
	return best
}

func (m model) eventLines(w int) []string {
	if m.stats.Sent == 0 {
		return nil
	}
	t := i18n.T
	out := []string{labelStyle.Render(t.Events)}
	events := m.stats.Events
	if len(events) == 0 {
		return append(out, dimStyle.Render(t.Quiet))
	}
	for i := len(events) - 1; i >= 0 && len(out) <= maxEvents; i-- {
		out = append(out, eventLine(events[i], w))
	}
	return out
}

func eventLine(e stats.Event, w int) string {
	t := i18n.T
	r := e.Result
	segs := []seg{{e.At.Local().Format(t.TimeLayout) + "  ", dimStyle}}
	switch e.Kind {
	case stats.Changed:
		segs = append(segs, seg{outcomeText(r), statusStyle(r.Status)})
		if r.Err != nil {
			segs[1].st = redStyle
		}
	case stats.Recovered:
		failures := fmt.Sprintf(t.Pick(e.Failures, t.Failures), e.Failures)
		segs = append(segs, seg{statusText(r.Status), statusStyle(r.Status)}, seg{" · " + fmt.Sprintf(t.Recovered, failures, formatElapsed(e.Outage)), greyStyle})
	case stats.NewAddr:
		segs = append(segs, seg{fmt.Sprintf(t.NewAddr, e.Addr), greyStyle})
	case stats.NewPoP:
		segs = append(segs, seg{fmt.Sprintf(t.NewPoP, e.Edge.Provider, e.Edge.PoP), greyStyle})
	case stats.NewCert:
		segs = append(segs, seg{fmt.Sprintf(t.NewCert, r.TLS.NotAfter.Local().Format(t.DateLayout)), greyStyle})
	}
	return line(w, segs...)
}

func keyWidth() int {
	t := i18n.T
	n := 0
	for _, k := range []string{t.KeyStatus, t.KeyTarget, t.KeySize, t.KeyServer, t.KeyCDN, t.KeyAddress, t.KeyVersion, t.KeyCipher, t.KeyCert, t.KeyExpiry} {
		n = max(n, len([]rune(k)))
	}
	return n
}

func kv(w int, key string, it [][]seg) string {
	kw := keyWidth()
	return dimStyle.Render(pad(key, kw)) + "  " + fitItems(it, w-kw-2)
}

func statusItems(r probe.Result) [][]seg {
	var chain []seg
	for _, h := range r.Redirects {
		chain = append(chain, seg{strconv.Itoa(h.Status), statusStyle(h.Status)}, seg{" → ", greyStyle})
	}
	out := [][]seg{append(chain, seg{statusText(r.Status), statusStyle(r.Status)})}
	if p := r.ShortProto(); p != "" {
		out = append(out, []seg{{p, greyStyle}})
	}
	if probe.AdvertisesHTTP3(r.Header) {
		out = append(out, []seg{{i18n.T.HTTP3, greyStyle}})
	}
	return out
}

func (m model) targetItems(r probe.Result) [][]seg {
	switch {
	case len(r.Redirects) > 0:
		return items(hiStyle, r.URL)
	case r.Status/100 == 3 && r.Header.Get("Location") != "":
		out := items(hiStyle, r.Header.Get("Location"))
		if !m.opts.Follow {
			out = append(out, []seg{{i18n.T.FollowHint, dimStyle}})
		}
		return out
	}
	return nil
}

func (m model) edgeItems(r probe.Result) (string, [][]seg) {
	t := i18n.T
	key, parts := t.KeyServer, []string{r.Header.Get("Server")}
	if e, ok := probe.DetectEdge(r.Header); ok {
		key, parts = t.KeyCDN, []string{e.Provider, e.PoP}
	}
	if ratio, ok := m.stats.CacheRatio(); ok {
		parts = append(parts, fmt.Sprintf(t.Cache, strings.TrimSpace(decimal(ratio, 0)+t.Percent)))
	}
	return key, items(hiStyle, parts...)
}

func (m model) addrItems(r probe.Result) [][]seg {
	t := i18n.T
	family := "IPv4"
	if r.Addr.Addr().Is6() && !r.Addr.Addr().Is4In6() {
		family = "IPv6"
	}
	n := len(m.stats.Addrs())
	return items(hiStyle, r.Addr.String(), family, fmt.Sprintf(t.Pick(n, t.Addresses), n))
}

func (m model) responseLines(w int) []string {
	t := i18n.T
	out := []string{labelStyle.Render(t.Response)}
	last, ok := m.stats.Last()
	if !ok {
		return append(out, line(w, seg{t.Waiting, dimStyle}))
	}
	r, answered := m.stats.LastAnswered()
	if last.Err != nil {
		out = append(out, kv(w, t.KeyStatus, [][]seg{{{errorText(last.Err), redStyle}}, {{formatTook(last.Total), dimStyle}}}))
	} else {
		out = append(out, kv(w, t.KeyStatus, statusItems(r)))
		if target := m.targetItems(r); target != nil {
			out = append(out, kv(w, t.KeyTarget, target))
		}
		if s := sizeText(r); s != "" {
			out = append(out, kv(w, t.KeySize, items(hiStyle, s)))
		}
	}
	if !answered {
		return out
	}
	if key, edge := m.edgeItems(r); edge != nil {
		out = append(out, kv(w, key, edge))
	}
	if r.Addr.IsValid() {
		out = append(out, kv(w, t.KeyAddress, m.addrItems(r)))
	}
	return out
}

func (m model) expiry(info *probe.TLSInfo, format string) (string, lipgloss.Style) {
	left := info.NotAfter.Sub(m.now)
	switch {
	case left <= 0:
		return fmt.Sprintf(i18n.T.ExpiredFor, formatSpan(-left)), redStyle
	case left < 3*24*time.Hour:
		return fmt.Sprintf(format, formatSpan(left)), redStyle
	case left < 14*24*time.Hour:
		return fmt.Sprintf(format, formatSpan(left)), orangeStyle
	}
	return fmt.Sprintf(format, formatSpan(left)), hiStyle
}

func cipherName(id uint16) string {
	if id == 0 {
		return ""
	}
	return strings.TrimPrefix(tls.CipherSuiteName(id), "TLS_")
}

func curveName(id tls.CurveID) string {
	if id == 0 {
		return ""
	}
	return id.String()
}

func (m model) tlsLines(w int) []string {
	t := i18n.T
	r, ok := m.stats.LastAnswered()
	if !ok {
		return nil
	}
	head := labelStyle.Render(t.TLS)
	if r.TLS == nil {
		return []string{head, line(w, seg{t.NoTLS, dimStyle})}
	}
	info := r.TLS
	if info.VerifyErr != nil {
		head += "  " + line(w-len(t.TLS)-2, seg{fmt.Sprintf(t.Unverified, errorText(info.VerifyErr)), redStyle})
	}
	out := []string{head, kv(w, t.KeyVersion, items(hiStyle, tls.VersionName(info.Version), curveName(info.Curve)))}
	if c := cipherName(info.Cipher); c != "" {
		out = append(out, kv(w, t.KeyCipher, items(hiStyle, c)))
	}
	if info.Subject != "" {
		out = append(out, kv(w, t.KeyCert, items(hiStyle, info.Subject, info.Issuer)))
	}
	if !info.NotAfter.IsZero() {
		text, st := m.expiry(info, t.In)
		out = append(out, kv(w, t.KeyExpiry, [][]seg{{{text, st}}, {{info.NotAfter.Local().Format(t.DateLayout), dimStyle}}}))
	}
	return out
}

func (m model) detailLines(w, mode int) []string {
	switch mode {
	case 2:
		if w >= sideBySide {
			half := (w - 4) / 2
			return join(half, 4, m.responseLines(half), m.tlsLines(w-4-half))
		}
		return column(m.responseLines(w), m.tlsLines(w))
	case 1:
		return m.compactLines(w)
	}
	return nil
}

func (m model) compactLines(w int) []string {
	t := i18n.T
	last, ok := m.stats.Last()
	if !ok {
		return []string{line(w, seg{t.Waiting, dimStyle})}
	}
	r, answered := m.stats.LastAnswered()
	var first [][]seg
	if last.Err != nil {
		first = [][]seg{{{errorText(last.Err), redStyle}}, {{formatTook(last.Total), dimStyle}}}
	} else {
		first = slices.Concat(statusItems(r)[:1], items(greyStyle, r.ShortProto(), sizeText(r)), m.targetItems(r))
	}
	if !answered {
		return []string{fitItems(first, w)}
	}
	_, edge := m.edgeItems(r)
	if last.Err == nil {
		first = append(first, edge...)
	}
	var second [][]seg
	if r.Addr.IsValid() {
		addr := m.addrItems(r)
		second = addr[:min(2, len(addr))]
	}
	if r.TLS != nil {
		text, st := m.expiry(r.TLS, t.ExpiresIn)
		second = append(second, []seg{{tls.VersionName(r.TLS.Version), greyStyle}}, []seg{{text, st}})
	}
	if len(second) == 0 {
		return []string{fitItems(first, w)}
	}
	return []string{fitItems(first, w), fitItems(second, w)}
}

func (m model) headerListLines(w, n int) []string {
	entries := m.headerEntries()
	if n <= 0 || len(entries) == 0 {
		return nil
	}
	t := i18n.T
	head := labelStyle.Render(fmt.Sprintf("%s · %d", t.Headers, len(entries)))
	dot := yellowStyle.Render("●") + " "
	if long := dot + dimStyle.Render(t.Changed); lipgloss.Width(head)+2+lipgloss.Width(long) <= w {
		head = justify(head, long, w)
	} else {
		head = spread(head, dot+dimStyle.Render(t.ChangedShort), w)
	}
	nameW := 0
	for _, e := range entries {
		nameW = max(nameW, len(e.name))
	}
	nameW = min(nameW, 20, w*2/5)
	shown, more := entries, 0
	if len(entries) > n {
		shown, more = entries[:n-1], len(entries)-n+1
	}
	out := []string{head}
	for _, e := range shown {
		st := greyStyle
		if e.changed {
			st = yellowStyle
		}
		out = append(out, dimStyle.Render(pad(truncate(e.name, nameW), nameW))+"  "+st.Render(truncate(e.value, w-nameW-2)))
	}
	if more > 0 {
		out = append(out, dimStyle.Render(fmt.Sprintf(t.Pick(more, t.More), more)))
	}
	return out
}

func (m model) signatureLine(w int) string {
	link := "\x1b]8;;" + SignatureURL + "\x1b\\" + dimStyle.Render("rudeops.com") + "\x1b]8;;\x1b\\"
	sig := dimStyle.Render(i18n.T.PoweredBy) + yellowStyle.Bold(true).Render("RudeOps") + dimStyle.Render("   ·   ") + link
	return lipgloss.PlaceHorizontal(w, lipgloss.Center, sig)
}
