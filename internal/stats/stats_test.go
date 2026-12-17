package stats

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/rudeops/rudeping/internal/probe"
)

func ok(seq int, ms int, addr string, h http.Header) probe.Result {
	return probe.Result{
		Seq:    seq,
		Total:  time.Duration(ms) * time.Millisecond,
		Status: 200,
		Addr:   netip.MustParseAddrPort(addr),
		Header: h,
	}
}

func TestSummary(t *testing.T) {
	s := New()
	for i, ms := range []int{100, 140, 120, 400, 110} {
		s.Add(ok(i+1, ms, "203.0.113.42:443", nil))
	}
	s.Add(probe.Result{Seq: 6, Err: errors.New("délai dépassé"), Total: 10 * time.Second})
	sum, _ := s.Summary()
	ms := time.Millisecond
	want := Summary{Count: 5, Min: 100 * ms, Avg: 174 * ms, Max: 400 * ms, P95: 400 * ms, Jitter: 157500 * time.Microsecond}
	if sum != want {
		t.Errorf("résumé %+v, attendu %+v", sum, want)
	}
	if a, _ := s.Availability(); a < 83.3 || a > 83.4 {
		t.Errorf("disponibilité %.2f", a)
	}
}

func TestSummaryIgnoresArrivalOrder(t *testing.T) {
	s := New()
	for i, ms := range rand.Perm(100) {
		s.Add(ok(i+1, ms+1, "203.0.113.42:443", nil))
	}
	sum, _ := s.Summary()
	ms := time.Millisecond
	if sum.Min != ms || sum.Max != 100*ms || sum.P95 != 95*ms || sum.Avg != 50500*time.Microsecond {
		t.Errorf("résumé %+v", sum)
	}
}

func TestServerErrorsCountAsFailures(t *testing.T) {
	s := New()
	r := ok(1, 80, "203.0.113.42:443", nil)
	r.Status = 503
	s.Add(r)
	s.Add(ok(2, 80, "203.0.113.42:443", nil))
	if s.Failed != 1 {
		t.Errorf("%d échecs, attendu 1", s.Failed)
	}
	if sum, _ := s.Summary(); sum.Max != 80*time.Millisecond {
		t.Errorf("les réponses 5xx doivent compter dans les temps : %+v", sum)
	}
}

func TestRecentIsBounded(t *testing.T) {
	s := New()
	for i := range Keep + 10 {
		s.Add(ok(i+1, 100, "203.0.113.42:443", nil))
	}
	if len(s.Recent) != Keep || s.Recent[0].Seq != 11 || s.Recent[Keep-1].Seq != Keep+10 {
		t.Errorf("historique : %d sondes, de %d à %d", len(s.Recent), s.Recent[0].Seq, s.Recent[len(s.Recent)-1].Seq)
	}
}

func TestChangedHeadersAndAddrs(t *testing.T) {
	s := New()
	s.Add(ok(1, 100, "203.0.113.42:443", http.Header{"Age": {"10"}, "Server": {"nginx"}, "Date": {"a"}, "X-Cache": {"HIT"}}))
	s.Add(ok(2, 100, "203.0.113.43:443", http.Header{"Age": {"11"}, "Server": {"nginx"}, "Date": {"b"}, "X-Cache": {"HIT"}}))
	if len(s.Changed) != 1 || !s.Changed["Age"] {
		t.Errorf("en-têtes changés : %v", s.Changed)
	}
	if len(s.Addrs()) != 2 {
		t.Errorf("adresses : %v", s.Addrs())
	}
	if r, _ := s.CacheRatio(); r != 100 {
		t.Errorf("cache : %.0f %%", r)
	}
}

func at(seq int) time.Time { return time.Date(2026, 10, 25, 11, 0, seq, 0, time.UTC) }

func TestEvents(t *testing.T) {
	s := New()
	add := func(r probe.Result) {
		r.At = at(r.Seq)
		s.Add(r)
	}
	add(ok(1, 100, "203.0.113.42:443", http.Header{"X-Served-By": {"cache-cdg20741-CDG"}}))
	add(ok(2, 100, "203.0.113.43:443", http.Header{"X-Served-By": {"cache-cdg20741-CDG"}}))
	add(ok(3, 100, "203.0.113.42:443", nil))
	add(probe.Result{Seq: 4, Err: context.DeadlineExceeded})
	add(probe.Result{Seq: 5, Err: context.DeadlineExceeded})
	add(probe.Result{Seq: 6, Status: 503})
	add(ok(7, 100, "203.0.113.42:443", http.Header{"X-Served-By": {"cache-fra-etou8220123-FRA"}}))
	r := ok(8, 100, "203.0.113.42:443", nil)
	r.Status = 404
	add(r)
	want := []struct {
		kind EventKind
		seq  int
	}{{NewAddr, 2}, {Changed, 4}, {Changed, 6}, {Recovered, 7}, {NewPoP, 7}, {Changed, 8}}
	if len(s.Events) != len(want) {
		t.Fatalf("%d événements, attendu %d : %+v", len(s.Events), len(want), s.Events)
	}
	for i, w := range want {
		if e := s.Events[i]; e.Kind != w.kind || e.Result.Seq != w.seq {
			t.Errorf("événement %d : type %d sonde %d, attendu type %d sonde %d", i, e.Kind, e.Result.Seq, w.kind, w.seq)
		}
	}
	if e := s.Events[3]; e.Failures != 3 || e.Outage != 3*time.Second {
		t.Errorf("rétablissement : %d échecs en %s", e.Failures, e.Outage)
	}
	if e := s.Events[4]; e.Edge != (probe.Edge{Provider: "Fastly", PoP: "FRA"}) {
		t.Errorf("nouveau PoP : %+v", e.Edge)
	}
}

func TestOutage(t *testing.T) {
	s := New()
	add := func(r probe.Result) {
		r.At = at(r.Seq)
		s.Add(r)
	}
	add(ok(1, 100, "203.0.113.42:443", nil))
	if n, _ := s.Outage(); n != 0 {
		t.Errorf("panne après une réussite : %d échecs", n)
	}
	add(probe.Result{Seq: 2, Err: context.DeadlineExceeded})
	add(probe.Result{Seq: 3, Status: 503})
	if n, since := s.Outage(); n != 2 || !since.Equal(at(2)) {
		t.Errorf("panne : %d échecs depuis %s, attendu 2 depuis %s", n, since, at(2))
	}
	r := ok(4, 100, "203.0.113.42:443", nil)
	r.Status = 404
	add(r)
	if n, _ := s.Outage(); n != 0 {
		t.Errorf("une 404 prolonge la panne : %d échecs", n)
	}
}

func TestTally(t *testing.T) {
	s := New()
	for i := range 5 {
		s.Add(ok(i+1, 100, "203.0.113.42:443", nil))
	}
	s.Add(probe.Result{Seq: 6, Err: context.DeadlineExceeded})
	s.Add(probe.Result{Seq: 7, Status: 503})
	s.Add(probe.Result{Seq: 8, Status: 503})
	got := s.Tally()
	want := []Count{{Outcome{Status: 200}, 5}, {Outcome{Status: 503}, 2}, {Outcome{Kind: probe.ErrTimeout}, 1}}
	if !slices.Equal(got, want) {
		t.Errorf("répartition %+v, attendu %+v", got, want)
	}
}

func TestFailureFromTheStartIsAnEvent(t *testing.T) {
	s := New()
	for seq := 1; seq <= 3; seq++ {
		s.Add(probe.Result{Seq: seq, At: at(seq), Err: context.DeadlineExceeded})
	}
	s.Add(ok(4, 100, "203.0.113.42:443", nil))
	if len(s.Events) != 2 || s.Events[0].Kind != Changed || s.Events[1].Kind != Recovered || s.Events[1].Failures != 3 {
		t.Errorf("événements : %+v", s.Events)
	}
}
