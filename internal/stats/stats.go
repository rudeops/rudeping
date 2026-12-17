package stats

import (
	"cmp"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/rudeops/rudeping/internal/probe"
)

const (
	Keep       = 240
	KeepEvents = 50
)

type Stats struct {
	Recent  []probe.Result
	Events  []Event
	Sent    int
	Failed  int
	Changed map[string]bool

	totals    []time.Duration
	sum       time.Duration
	jitterSum time.Duration
	last      probe.Result
	answered  bool
	outcomes  map[Outcome]int
	prev      Outcome
	streak    int
	streakAt  time.Time
	addrs     []netip.Addr
	pops      []probe.Edge
	certs     []string
	hits      int
	misses    int
}

type Summary struct {
	Count                      int
	Min, Avg, Max, P95, Jitter time.Duration
}

type Outcome struct {
	Status int
	Kind   probe.ErrKind
}

func OutcomeOf(r probe.Result) Outcome {
	if r.Err != nil {
		return Outcome{Kind: probe.Classify(r.Err)}
	}
	return Outcome{Status: r.Status}
}

func (o Outcome) Failed() bool { return o.Status == 0 || o.Status >= 500 }

type Count struct {
	Outcome
	N int
}

type EventKind int

const (
	Changed EventKind = iota
	Recovered
	NewAddr
	NewPoP
	NewCert
)

type Event struct {
	At       time.Time
	Kind     EventKind
	Result   probe.Result
	Failures int
	Outage   time.Duration
	Addr     netip.Addr
	Edge     probe.Edge
}

func New() *Stats { return &Stats{Changed: map[string]bool{}, outcomes: map[Outcome]int{}} }

func (s *Stats) Add(r probe.Result) {
	s.Sent++
	if len(s.Recent) == Keep {
		copy(s.Recent, s.Recent[1:])
		s.Recent = s.Recent[:Keep-1]
	}
	s.Recent = append(s.Recent, r)
	s.track(r)
	if r.Failed() {
		s.Failed++
	}
	if r.Err != nil {
		return
	}
	if s.answered {
		s.jitterSum += (r.Total - s.last.Total).Abs()
		s.Changed = changes(s.last.Header, r.Header)
	}
	first := !s.answered
	s.last, s.answered = r, true
	i, _ := slices.BinarySearch(s.totals, r.Total)
	s.totals = slices.Insert(s.totals, i, r.Total)
	s.sum += r.Total
	if a := r.Addr.Addr(); a.IsValid() && !slices.Contains(s.addrs, a) {
		s.addrs = append(s.addrs, a)
		if !first {
			s.event(Event{At: r.At, Kind: NewAddr, Result: r, Addr: a})
		}
	}
	if e, ok := probe.DetectEdge(r.Header); ok && e.PoP != "" && !slices.Contains(s.pops, e) {
		if len(s.pops) > 0 {
			s.event(Event{At: r.At, Kind: NewPoP, Result: r, Edge: e})
		}
		s.pops = append(s.pops, e)
	}
	if r.TLS != nil && !slices.Contains(s.certs, r.TLS.Identity()) {
		if len(s.certs) > 0 {
			s.event(Event{At: r.At, Kind: NewCert, Result: r})
		}
		s.certs = append(s.certs, r.TLS.Identity())
	}
	if hit, ok := probe.CacheHit(r.Header); ok {
		if hit {
			s.hits++
		} else {
			s.misses++
		}
	}
}

func (s *Stats) track(r probe.Result) {
	o := OutcomeOf(r)
	s.outcomes[o]++
	switch {
	case s.Sent > 1 && o == s.prev:
	case o.Failed():
		s.event(Event{At: r.At, Kind: Changed, Result: r})
	case s.Sent == 1:
	case s.prev.Failed():
		s.event(Event{At: r.At, Kind: Recovered, Result: r, Failures: s.streak, Outage: r.At.Sub(s.streakAt)})
	default:
		s.event(Event{At: r.At, Kind: Changed, Result: r})
	}
	s.prev = o
	switch {
	case !o.Failed():
		s.streak = 0
	case s.streak == 0:
		s.streak, s.streakAt = 1, r.At
	default:
		s.streak++
	}
}

func (s *Stats) event(e Event) {
	if len(s.Events) == KeepEvents {
		s.Events = slices.Delete(s.Events, 0, 1)
	}
	s.Events = append(s.Events, e)
}

func (s *Stats) Last() (probe.Result, bool) {
	if len(s.Recent) == 0 {
		return probe.Result{}, false
	}
	return s.Recent[len(s.Recent)-1], true
}

func (s *Stats) LastAnswered() (probe.Result, bool) { return s.last, s.answered }

func (s *Stats) Outage() (int, time.Time) { return s.streak, s.streakAt }

func (s *Stats) Summary() (Summary, bool) {
	n := len(s.totals)
	if n == 0 {
		return Summary{}, false
	}
	out := Summary{
		Count: n,
		Min:   s.totals[0],
		Max:   s.totals[n-1],
		Avg:   s.sum / time.Duration(n),
		P95:   s.totals[min(n-1, (n*95+99)/100-1)],
	}
	if n > 1 {
		out.Jitter = s.jitterSum / time.Duration(n-1)
	}
	return out, true
}

func (s *Stats) Availability() (float64, bool) {
	if s.Sent == 0 {
		return 0, false
	}
	return float64(s.Sent-s.Failed) / float64(s.Sent) * 100, true
}

func (s *Stats) Tally() []Count {
	var out []Count
	for _, o := range slices.Collect(maps.Keys(s.outcomes)) {
		out = append(out, Count{o, s.outcomes[o]})
	}
	slices.SortFunc(out, func(a, b Count) int {
		return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(a.Status, b.Status), cmp.Compare(a.Kind, b.Kind))
	})
	return out
}

func (s *Stats) Addrs() []netip.Addr { return s.addrs }

func (s *Stats) CacheRatio() (float64, bool) {
	n := s.hits + s.misses
	if n == 0 {
		return 0, false
	}
	return float64(s.hits) / float64(n) * 100, true
}

func changes(prev, cur http.Header) map[string]bool {
	out := map[string]bool{}
	for k, v := range cur {
		if k != "Date" && strings.Join(prev[k], "\n") != strings.Join(v, "\n") {
			out[k] = true
		}
	}
	return out
}
