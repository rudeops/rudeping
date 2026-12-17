package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/rudeops/rudeping/internal/i18n"
	"github.com/rudeops/rudeping/internal/probe"
	"github.com/rudeops/rudeping/internal/theme"
)

const (
	defaultTextWidth = 80
	maxTextWidth     = 120
	minTextWidth     = 50
	wideWidth        = 100
	sideBySide       = 76
	minHeaders       = 4
	maxEvents        = 3
	maxChart         = 10
)

func style(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

var (
	hiStyle        = style(theme.WhiteHex)
	boldStyle      = style(theme.WhiteHex).Bold(true)
	greyStyle      = style(theme.GreyHex)
	dimStyle       = style(theme.DimHex)
	labelStyle     = style(theme.DimHex).Bold(true)
	yellowStyle    = style(theme.YellowHex)
	orangeStyle    = style(theme.OrangeHex)
	redStyle       = style(theme.RedHex)
	lightBlueStyle = style(theme.LightBlueHex)
	blueStyle      = style(theme.BlueHex)
	deepBlueStyle  = style(theme.DeepBlueHex)
	trackStyle     = style(theme.TrackHex)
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

func (m model) View() string {
	w := textWidth(m.width)
	if w < minTextWidth {
		return m.tooSmall()
	}
	lines := m.layout(w)
	if lines == nil {
		return m.tooSmall()
	}
	for i, l := range lines {
		lines[i] = pad(l, w)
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

type shape struct {
	wide    bool
	big     bool
	steps   int
	chart   int
	events  bool
	details int
	headers bool
	footer  bool
	sig     bool
	tight   bool
}

type plan struct {
	shape
	most, least int
}

func plans(w int) []plan {
	var out []plan
	if w >= wideWidth {
		out = append(out,
			plan{shape{wide: true, big: true, steps: 2, events: true, headers: true, footer: true, sig: true}, maxChart, 3},
			plan{shape{wide: true, big: true, steps: 2, events: true, headers: true, footer: true}, maxChart, 3},
			plan{shape{wide: true, big: true, steps: 1, events: true, headers: true, footer: true}, maxChart, 2},
			plan{shape{wide: true, big: true, steps: 1, events: true, headers: true}, maxChart, 2},
			plan{shape{wide: true, big: true, steps: 1, headers: true}, maxChart, 2},
		)
	}
	return append(out,
		plan{shape{big: true, steps: 2, events: true, details: 2, headers: true, footer: true, sig: true}, 6, 3},
		plan{shape{big: true, steps: 2, events: true, details: 2, footer: true, sig: true}, 6, 2},
		plan{shape{big: true, steps: 2, details: 2, footer: true, sig: true}, 6, 2},
		plan{shape{big: true, steps: 2, details: 2, footer: true}, 6, 2},
		plan{shape{big: true, steps: 2, details: 1, footer: true}, 6, 2},
		plan{shape{big: true, steps: 1, details: 1, footer: true}, 4, 2},
		plan{shape{big: true, steps: 1, details: 1}, 4, 1},
		plan{shape{steps: 1, details: 1}, 4, 1},
		plan{shape{details: 1}, 4, 1},
		plan{shape{}, 2, 1},
		plan{shape{details: 1, tight: true}, 4, 1},
		plan{shape{tight: true}, 1, 1},
	)
}

func (m model) layout(w int) []string {
	for _, p := range plans(w) {
		for rows := p.most; rows >= p.least; rows-- {
			sh := p.shape
			sh.chart = rows
			if lines, ok := m.render(w, sh); ok {
				return lines
			}
		}
	}
	return nil
}

func (m model) render(w int, sh shape) ([]string, bool) {
	head := m.headerLines(w)
	var footer, sig []string
	if sh.footer {
		footer = []string{dimStyle.Render(i18n.T.Keys)}
	}
	if sh.sig {
		sig = []string{m.signatureLine(w)}
	}
	if sh.wide {
		return stack(m.height, sh.tight, head, m.wideBody(w, sh), footer, sig)
	}
	blocks := [][]string{head, m.heroLines(w, sh.big), m.stepLines(w, sh.steps), m.historyLines(w, sh.chart)}
	if sh.events {
		blocks = append(blocks, m.eventLines(w))
	}
	blocks = append(blocks, m.detailLines(w, sh.details))
	if n := len(m.headerEntries()); sh.headers && n > 0 {
		rows := n
		if m.height > 0 {
			rows = m.height - height(sh.tight, append(blocks, footer, sig)...) - 2
		}
		if rows < min(n, minHeaders) {
			return nil, false
		}
		blocks = append(blocks, m.headerListLines(w, min(rows, n)))
	}
	return stack(m.height, sh.tight, append(blocks, footer, sig)...)
}

func (m model) wideBody(w int, sh shape) []string {
	rw := min(46, max(40, w-74))
	lw := w - 4 - rw
	left := column(m.heroLines(lw, sh.big), m.stepLines(lw, sh.steps), m.historyLines(lw, sh.chart))
	blocks := [][]string{m.responseLines(rw), m.tlsLines(rw)}
	if sh.events {
		blocks = append(blocks, m.eventLines(rw))
	}
	right := column(blocks...)
	if rows := len(left) - len(right) - 2; sh.headers && rows >= 2 {
		right = column(right, m.headerListLines(rw, rows))
	}
	return join(lw, 4, left, right)
}

func height(tight bool, blocks ...[]string) int {
	h, n := 0, 0
	for _, b := range blocks {
		if len(b) > 0 {
			h += len(b)
			n++
		}
	}
	if tight || n == 0 {
		return h
	}
	return h + n - 1
}

func stack(h int, tight bool, blocks ...[]string) ([]string, bool) {
	used := height(tight, blocks...)
	if h > 0 && used > h {
		return nil, false
	}
	gap := 1
	switch {
	case tight:
		gap = 0
	case h > 0 && 2*used-height(true, blocks...) <= h:
		gap = 2
	}
	var out []string
	for _, b := range blocks {
		if len(b) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, make([]string, gap)...)
		}
		out = append(out, b...)
	}
	return out, true
}

func column(blocks ...[]string) []string {
	out, _ := stack(0, false, blocks...)
	return out
}

func join(lw, gap int, left, right []string) []string {
	out := make([]string, max(len(left), len(right)))
	for i := range out {
		var l, r string
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = pad(l, lw) + strings.Repeat(" ", gap) + r
	}
	return out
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
		n := segsWidth(it)
		if i > 0 {
			n += 3
		}
		if used+n > w {
			if i == 0 {
				return line(w, it...)
			}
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

func items(first lipgloss.Style, parts ...string) [][]seg {
	var out [][]seg
	for _, p := range parts {
		if p == "" {
			continue
		}
		st := greyStyle
		if len(out) == 0 {
			st = first
		}
		out = append(out, []seg{{p, st}})
	}
	return out
}

func justify(left, right string, w int) string {
	gap := max(1, w-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func spread(left, right string, w int) string {
	if right == "" || lipgloss.Width(left)+2+lipgloss.Width(right) > w {
		return left
	}
	return justify(left, right, w)
}

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

func lpad(s string, w int) string {
	return strings.Repeat(" ", max(0, w-lipgloss.Width(s))) + s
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
