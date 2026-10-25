package ui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rudeops/rudeping/internal/i18n"
	"github.com/rudeops/rudeping/internal/probe"
	"github.com/rudeops/rudeping/internal/stats"
	"github.com/rudeops/rudeping/internal/theme"
)

const (
	defaultTextWidth = 80
	maxTextWidth     = 120
	minTextWidth     = 50
	bigWidth         = 72
	sideWidth        = 90
	minHeaders       = 4
	maxEvents        = 3
)

func style(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

var (
	hiStyle     = style(theme.WhiteHex)
	boldStyle   = style(theme.WhiteHex).Bold(true)
	greyStyle   = style(theme.GreyHex)
	dimStyle    = style(theme.DimHex)
	labelStyle  = style(theme.DimHex).Bold(true)
	yellowStyle = style(theme.YellowHex)
	orangeStyle = style(theme.OrangeHex)
	redStyle    = style(theme.RedHex)
	greenStyle  = style(theme.GreenHex)
	blueStyle   = style(theme.BlueHex)
	indigoStyle = style(theme.IndigoHex)
	purpleStyle = style(theme.PurpleHex)
	trackStyle  = style(theme.TrackHex)
)

type model struct {
	*core
	width, height int
}

func New(opts Options) tea.Model {
	return model{core: newCore(opts, time.Now())}
}

type (
	refreshMsg time.Time
	startMsg   struct{}
	resultMsg  probe.Result
)

func refresh() tea.Cmd {
	return tea.Tick(refreshEvery, func(t time.Time) tea.Msg { return refreshMsg(t) })
}

func (m model) Init() tea.Cmd { return tea.Batch(refresh(), m.begin()) }

func (m model) begin() tea.Cmd {
	if m.done() || m.opts.Probe == nil {
		return nil
	}
	if m.paused {
		m.due = true
		return nil
	}
	m.probing, m.probeAt = true, time.Now()
	m.now = m.probeAt
	seq, run := m.stats.Sent+1, m.opts.Probe
	return func() tea.Msg { return resultMsg(run(seq)) }
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case " ":
			m.paused = !m.paused
			if !m.paused && m.due {
				m.due = false
				return m, m.begin()
			}
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case refreshMsg:
		m.now = time.Time(msg)
		return m, refresh()
	case startMsg:
		return m, m.begin()
	case resultMsg:
		r := probe.Result(msg)
		m.stats.Add(r)
		if m.opts.OnResult != nil {
			m.opts.OnResult(r)
		}
		m.probing, m.now = false, time.Now()
		if m.done() {
			return m, nil
		}
		next := max(0, m.probeAt.Add(m.opts.Interval).Sub(m.now))
		return m, tea.Tick(next, func(time.Time) tea.Msg { return startMsg{} })
	}
	return m, nil
}

type block struct {
	name  string
	lines []string
}

var (
	dropOrder = []string{"headers", "events", "signature", "footer", "big", "tls", "steps"}
	gapOrder  = []string{"hero", "history", "events", "details", "tls", "steps", "headers", "footer", "signature"}
)

func (m model) View() string {
	w := textWidth(m.width)
	if w < minTextWidth {
		return m.tooSmall()
	}
	blocks := m.fit(w)
	if blocks == nil {
		return m.tooSmall()
	}
	var lines []string
	for i, b := range blocks {
		if b.gap && i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, b.lines...)
	}
	for i, l := range lines {
		lines[i] = l + strings.Repeat(" ", max(0, w-lipgloss.Width(l)))
	}
	return m.place(strings.Join(lines, "\n"))
}

func textWidth(cols int) int {
	switch {
	case cols == 0:
		return defaultTextWidth
	case cols < 64:
		return cols - 2
	default:
		return min(maxTextWidth, cols-4)
	}
}

func (m model) place(s string) string {
	if m.width == 0 {
		return s
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, s)
}

func (m model) tooSmall() string {
	lines := strings.Split(lipgloss.NewStyle().Width(max(1, m.width)).Align(lipgloss.Center).Render(i18n.T.TooSmall), "\n")
	if m.height > 0 {
		lines = lines[:min(len(lines), m.height)]
	}
	return m.place(dimStyle.Render(strings.Join(lines, "\n")))
}

type spaced struct {
	block
	gap bool
}

type shape struct {
	chart, headers int
	dropped        []string
}

func (m model) fit(w int) []spaced {
	n := len(m.headerEntries())
	least := min(n, minHeaders)
	for _, rows := range []int{4, 3, 2} {
		if s, ok := m.try(w, shape{chart: rows, headers: n}, -1); ok {
			return s
		}
		excess := height(m.blocks(w, shape{chart: rows, headers: n}), -1) - m.height
		if h := n - excess; h >= least {
			if s, ok := m.try(w, shape{chart: rows, headers: h}, -1); ok {
				return s
			}
		}
	}
	for k := 1; k <= len(dropOrder); k++ {
		for rows := 4; rows >= 1; rows-- {
			if s, ok := m.try(w, shape{chart: rows, headers: least, dropped: dropOrder[:k]}, -1); ok {
				return s
			}
		}
	}
	for _, gaps := range []int{3, 0} {
		for k := range len(dropOrder) + 1 {
			if s, ok := m.try(w, shape{chart: 1, headers: least, dropped: dropOrder[:k]}, gaps); ok {
				return s
			}
		}
	}
	return nil
}

func height(blocks []block, gaps int) int {
	h := 0
	for _, b := range blocks {
		h += len(b.lines)
	}
	if gaps < 0 {
		gaps = len(blocks) - 1
	}
	return h + min(gaps, len(blocks)-1)
}

func (m model) try(w int, sh shape, gaps int) ([]spaced, bool) {
	blocks := m.blocks(w, sh)
	if m.height > 0 && height(blocks, gaps) > m.height {
		return nil, false
	}
	return withGaps(blocks, m.height-height(blocks, 0)), true
}

func withGaps(blocks []block, spare int) []spaced {
	out := make([]spaced, len(blocks))
	for i, b := range blocks {
		out[i].block = b
	}
	if spare < 0 {
		spare = len(blocks)
	}
	for _, name := range gapOrder {
		for i := range out {
			if spare > 0 && i > 0 && out[i].name == name && !out[i].gap {
				out[i].gap = true
				spare--
			}
		}
	}
	return out
}

func (m model) blocks(w int, sh shape) []block {
	drop := func(name string) bool { return slices.Contains(sh.dropped, name) }
	var out []block
	add := func(name string, lines []string) {
		if !drop(name) && len(lines) > 0 {
			out = append(out, block{name, lines})
		}
	}
	add("header", m.headerLines(w))
	add("hero", m.heroLines(w, !drop("big")))
	add("steps", m.stepLines(w))
	add("history", m.historyLines(w, sh.chart))
	add("events", m.eventLines(w))
	if w >= sideWidth && !drop("tls") {
		add("details", m.detailLines(w))
	} else {
		add("details", m.responseLines(w))
		add("tls", m.tlsLines(w))
	}
	add("headers", m.headerListLines(w, sh.headers))
	add("footer", []string{dimStyle.Render(i18n.T.Keys)})
	add("signature", []string{m.signatureLine(w)})
	return out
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
	status := m.statusItems()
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

func (m model) statusItems() [][]seg {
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

func (m model) heroLines(w int, big bool) []string {
	t := i18n.T
	lat, av := m.latency(), m.availability()
	latStyle := hiStyle
	switch {
	case lat.failed:
		latStyle = redStyle
	case lat.slow:
		latStyle = orangeStyle
	}
	latValue := latStyle.Bold(true).Render(lat.value) + unit(lat.value, " "+t.Ms)
	avValue := boldStyle.Render(av.value()) + unit(av.value(), " %")
	details := slices.Concat(dimItems(lat.details[0]), dimItems(lat.details[1]))
	if w < bigWidth {
		return []string{
			justify(labelStyle.Render(t.Latency), latValue, w),
			fitItems(details, w),
			justify(labelStyle.Render(t.Availability)+"  "+fitItems(tallyItems(av.tally), w-lipgloss.Width(t.Availability)-10), avValue, w),
			availBar(av, w),
		}
	}
	lw := (w - 4) / 2
	rw := w - 4 - lw
	var left, right []string
	if big {
		left, right = bigLatency(lat, latStyle, lw), bigAvail(av, rw)
	} else {
		left = []string{justify(labelStyle.Render(t.Latency), latValue, lw), fitItems(details, lw)}
		right = []string{
			justify(labelStyle.Render(t.Availability)+"  "+fitItems(tallyItems(av.tally), rw-lipgloss.Width(t.Availability)-10), avValue, rw),
			availBar(av, rw),
		}
	}
	out := make([]string, len(left))
	for j := range out {
		out[j] = pad(left[j], lw) + "    " + right[j]
	}
	return out
}

func unit(value, u string) string {
	if value == "-" {
		return strings.Repeat(" ", len(u))
	}
	return greyStyle.Render(u)
}

func dimItems(parts []string) [][]seg {
	out := make([][]seg, len(parts))
	for i, p := range parts {
		out[i] = []seg{{p, dimStyle}}
	}
	return out
}

func tallyItems(tally []stats.Count) [][]seg {
	var out [][]seg
	for _, c := range tally {
		st := redStyle
		if c.Status != 0 {
			st = statusStyle(c.Status)
		}
		out = append(out, []seg{{outcomeLabel(c.Outcome), st}, {" ×" + strconv.Itoa(c.N), dimStyle}})
	}
	return out
}

func bigLatency(l latencyInfo, st lipgloss.Style, w int) []string {
	digits := bigNumber(l.value)
	suffix := " " + i18n.T.Ms
	room := w - lipgloss.Width(digits[0]) - len(suffix) - 2
	blank := strings.Repeat(" ", len(suffix))
	return []string{
		justify(labelStyle.Render(i18n.T.Latency), st.Render(digits[0])+blank, w),
		justify(fitItems(dimItems(l.details[0]), room), st.Render(digits[1])+unit(l.value, suffix), w),
		justify(fitItems(dimItems(l.details[1]), room), st.Render(digits[2])+blank, w),
	}
}

func bigAvail(a availInfo, w int) []string {
	digits := bigNumber(a.value())
	dw := lipgloss.Width(digits[0])
	return []string{
		justify(labelStyle.Render(i18n.T.Availability), hiStyle.Render(digits[0])+"  ", w),
		justify(fitItems(tallyItems(a.tally), w-dw-4), hiStyle.Render(digits[1])+unit(a.value(), " %"), w),
		availBar(a, w-dw-4) + "  " + hiStyle.Render(digits[2]) + "  ",
	}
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

func (m model) stepLines(w int) []string {
	r, ok := m.stats.LastAnswered()
	if !ok {
		return nil
	}
	t := i18n.T
	var legend []string
	for p, d := range r.Phases {
		if d > 0 {
			legend = append(legend, phaseStyle(probe.Phase(p)).Render("●")+" "+greyStyle.Render(t.Phases[p])+" "+hiStyle.Render(formatMs(d))+greyStyle.Render(" "+t.Ms))
		}
	}
	if r.Reused {
		legend = append(legend, dimStyle.Render(t.Reused))
	}
	label := labelStyle.Render(t.Steps)
	var out []string
	if one := strings.Join(legend, "  "); lipgloss.Width(label)+lipgloss.Width(one)+2 <= w {
		out = []string{justify(label, one, w)}
	} else {
		out = append([]string{label}, flow(legend, "  ", w)...)
	}
	return append(out, phaseBar(r.Phases, w))
}

func phaseStyle(p probe.Phase) lipgloss.Style {
	switch p {
	case probe.Redirect:
		return dimStyle
	case probe.DNS:
		return purpleStyle
	case probe.Connect:
		return indigoStyle
	case probe.Handshake:
		return blueStyle
	case probe.Wait:
		return yellowStyle
	}
	return greyStyle
}

func phaseBar(phases [probe.NumPhases]time.Duration, w int) string {
	var keys []probe.Phase
	var values []float64
	for p, d := range phases {
		if d > 0 {
			keys, values = append(keys, probe.Phase(p)), append(values, float64(d))
		}
	}
	if len(keys) == 0 {
		return trackStyle.Render(strings.Repeat("─", w))
	}
	var parts []string
	for i, n := range allocate(values, w-len(keys)+1) {
		parts = append(parts, phaseStyle(keys[i]).Render(strings.Repeat("━", n)))
	}
	return strings.Join(parts, " ")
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
	if len(recent) == 0 {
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
		head = justify(head, greyStyle.Render(t.Max+" "+formatMs(peak)+" "+t.Ms), w)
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
		st := phaseStyle(dominant(bounds, float64(lo), float64(lo+fill)))
		switch {
		case r.Status >= 500:
			st = redStyle
		case r.Status >= 400:
			st = orangeStyle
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
		if r.Err != nil {
			segs = append(segs, seg{errorText(r.Err), redStyle})
		} else {
			segs = append(segs, seg{statusText(r.Status), statusStyle(r.Status)})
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

type seg struct {
	s  string
	st lipgloss.Style
}

func line(w int, segs ...seg) string {
	var b strings.Builder
	left := w
	for _, sg := range segs {
		n := lipgloss.Width(sg.s)
		if n > left {
			b.WriteString(sg.st.Render(truncate(sg.s, left)))
			break
		}
		b.WriteString(sg.st.Render(sg.s))
		left -= n
	}
	return b.String()
}

func segsWidth(segs []seg) int {
	n := 0
	for _, s := range segs {
		n += lipgloss.Width(s.s)
	}
	return n
}

func itemsWidth(items [][]seg) int {
	n := 0
	for i, it := range items {
		if i > 0 {
			n += 3
		}
		n += segsWidth(it)
	}
	return n
}

func fitItems(items [][]seg, w int) string {
	var b strings.Builder
	used := 0
	for i, it := range items {
		n := itemsWidth(items[i : i+1])
		if i > 0 {
			n += 3
		}
		if used+n > w {
			break
		}
		if i > 0 {
			b.WriteString(dimStyle.Render(" · "))
		}
		for _, s := range it {
			b.WriteString(s.st.Render(s.s))
		}
		used += n
	}
	return b.String()
}

func (m model) detailLines(w int) []string {
	lw := (w - 4) / 2
	left, right := m.responseLines(lw), m.tlsLines(w-4-lw)
	n := max(len(left), len(right))
	out := make([]string, n)
	for i := range out {
		var l, r string
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = pad(l, lw) + "    " + r
	}
	return out
}

func (m model) responseLines(w int) []string {
	t := i18n.T
	out := []string{labelStyle.Render(t.Response)}
	last, ok := m.stats.Last()
	if !ok {
		return append(out, line(w, seg{t.Waiting, dimStyle}))
	}
	r, answered := m.stats.LastAnswered()
	switch {
	case last.Err != nil:
		out = append(out, line(w, seg{errorText(last.Err), redStyle}, seg{" · " + formatTook(last.Total), dimStyle}))
	case len(r.Redirects) > 0:
		var segs []seg
		for _, h := range r.Redirects {
			segs = append(segs, seg{strconv.Itoa(h.Status), statusStyle(h.Status)}, seg{" → ", greyStyle})
		}
		segs = append(segs, seg{statusText(r.Status), statusStyle(r.Status)}, seg{" · " + describe(r), greyStyle})
		out = append(out, line(w, segs...), line(w, seg{"→ ", greyStyle}, seg{r.URL, hiStyle}))
	case r.Status/100 == 3 && r.Header.Get("Location") != "":
		target := []seg{{"→ ", greyStyle}, {r.Header.Get("Location"), hiStyle}}
		if hint := " · " + t.FollowHint; !m.opts.Follow && segsWidth(target)+len([]rune(hint)) <= w {
			target = append(target, seg{hint, dimStyle})
		}
		out = append(out, line(w, seg{statusText(r.Status), statusStyle(r.Status)}, seg{" · " + describe(r), greyStyle}), line(w, target...))
	default:
		out = append(out, line(w, seg{statusText(r.Status), statusStyle(r.Status)}, seg{" · " + describe(r), greyStyle}))
	}
	if !answered {
		return out
	}
	var edge []string
	head := r.Header.Get("Server")
	if e, ok := probe.DetectEdge(r.Header); ok {
		head = e.Provider
		if e.PoP != "" {
			edge = append(edge, e.PoP)
		}
	}
	if ratio, ok := m.stats.CacheRatio(); ok {
		edge = append(edge, fmt.Sprintf(t.Cache, strings.TrimSpace(decimal(ratio, 0)+t.Percent)))
	}
	if probe.AdvertisesHTTP3(r.Header) {
		edge = append(edge, t.HTTP3)
	}
	if head != "" || len(edge) > 0 {
		rest := strings.Join(edge, " · ")
		if head != "" && rest != "" {
			rest = " · " + rest
		}
		out = append(out, line(w, seg{head, hiStyle}, seg{rest, greyStyle}))
	}
	if r.Addr.IsValid() {
		family := "IPv4"
		if r.Addr.Addr().Is6() && !r.Addr.Addr().Is4In6() {
			family = "IPv6"
		}
		n := len(m.stats.Addrs())
		out = append(out, line(w, seg{r.Addr.String(), hiStyle}, seg{" · " + family + " · " + fmt.Sprintf(t.Pick(n, t.Addresses), n), greyStyle}))
	}
	return out
}

func statusStyle(code int) lipgloss.Style {
	switch {
	case code >= 500:
		return redStyle
	case code >= 400:
		return orangeStyle
	case code >= 300:
		return blueStyle
	}
	return greenStyle
}

func (m model) tlsLines(w int) []string {
	t := i18n.T
	r, ok := m.stats.LastAnswered()
	if !ok {
		return nil
	}
	if r.TLS == nil {
		return []string{labelStyle.Render(t.TLS), line(w, seg{t.NoTLS, dimStyle})}
	}
	info := r.TLS
	head := labelStyle.Render(t.TLS)
	if info.VerifyErr != nil {
		head += "  " + line(w-5, seg{fmt.Sprintf(t.Unverified, errorText(info.VerifyErr)), redStyle})
	}
	version, suite := tlsSummary(info)
	if suite != "" {
		suite = " · " + suite
	}
	out := []string{head, line(w, seg{version, hiStyle}, seg{suite, greyStyle})}
	if info.Subject != "" {
		issuer := ""
		if info.Issuer != "" {
			issuer = " · " + info.Issuer
		}
		out = append(out, line(w, seg{info.Subject, hiStyle}, seg{issuer, greyStyle}))
	}
	if !info.NotAfter.IsZero() {
		left := info.NotAfter.Sub(m.now)
		text, st := fmt.Sprintf(t.ExpiresIn, formatSpan(left)), greyStyle
		switch {
		case left <= 0:
			text, st = fmt.Sprintf(t.ExpiredFor, formatSpan(-left)), redStyle
		case left < 3*24*time.Hour:
			st = redStyle
		case left < 14*24*time.Hour:
			st = orangeStyle
		}
		out = append(out, line(w, seg{text, st}, seg{" · " + info.NotAfter.Local().Format(t.DateLayout), dimStyle}))
	}
	return out
}

func (m model) headerListLines(w, n int) []string {
	entries := m.headerEntries()
	if n <= 0 || len(entries) == 0 {
		return nil
	}
	t := i18n.T
	head := labelStyle.Render(t.Headers)
	if legend := yellowStyle.Render("●") + " " + dimStyle.Render(t.Changed); lipgloss.Width(head)+lipgloss.Width(legend)+2 <= w {
		head = justify(head, legend, w)
	}
	nameW := 0
	for _, e := range entries {
		nameW = max(nameW, len(e.name))
	}
	nameW = min(nameW, 26, w/3)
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

func justify(left, right string, w int) string {
	gap := max(1, w-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

func flow(parts []string, sep string, w int) []string {
	var out []string
	cur := ""
	for _, p := range parts {
		switch {
		case cur == "":
			cur = p
		case lipgloss.Width(cur+sep+p) <= w:
			cur += sep + p
		default:
			out = append(out, cur)
			cur = p
		}
	}
	return append(out, cur)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return ""
	}
	return strings.TrimRight(string(r[:n-1]), " ·") + "…"
}
