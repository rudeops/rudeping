package report

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rudeops/rudeping/internal/probe"
	"github.com/rudeops/rudeping/internal/stats"
)

type Options struct {
	Interval  string   `json:"interval"`
	Timeout   string   `json:"timeout"`
	Method    string   `json:"method"`
	Follow    bool     `json:"follow"`
	Insecure  bool     `json:"insecure"`
	KeepAlive bool     `json:"keepalive"`
	IP        string   `json:"ip"`
	Headers   []string `json:"headers,omitempty"`
	Demo      bool     `json:"demo,omitempty"`
}

type Phases struct {
	Redirect float64 `json:"redirect"`
	DNS      float64 `json:"dns"`
	Connect  float64 `json:"connect"`
	TLS      float64 `json:"tls"`
	Server   float64 `json:"server"`
	Transfer float64 `json:"transfer"`
}

type TLS struct {
	Version     string    `json:"version"`
	Cipher      string    `json:"cipher,omitempty"`
	Curve       string    `json:"curve,omitempty"`
	Subject     string    `json:"subject,omitempty"`
	Issuer      string    `json:"issuer,omitempty"`
	NotAfter    time.Time `json:"not_after,omitzero"`
	VerifyError string    `json:"verify_error,omitempty"`
}

type Probe struct {
	Type      string              `json:"type,omitempty"`
	Seq       int                 `json:"seq"`
	At        time.Time           `json:"at"`
	OK        bool                `json:"ok"`
	Status    int                 `json:"status,omitempty"`
	Error     string              `json:"error,omitempty"`
	ErrorKind string              `json:"error_kind,omitempty"`
	TotalMs   float64             `json:"total_ms"`
	PhasesMs  Phases              `json:"phases_ms"`
	Proto     string              `json:"proto,omitempty"`
	Remote    string              `json:"remote,omitempty"`
	Reused    bool                `json:"reused,omitempty"`
	Size      int64               `json:"size,omitempty"`
	Truncated bool                `json:"truncated,omitempty"`
	Redirects []probe.Hop         `json:"redirects,omitempty"`
	URL       string              `json:"url,omitempty"`
	TLS       *TLS                `json:"tls,omitempty"`
	Headers   map[string][]string `json:"headers,omitempty"`
}

type Event struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Seq      int       `json:"seq"`
	Status   int       `json:"status,omitempty"`
	Error    string    `json:"error,omitempty"`
	Failures int       `json:"failures,omitempty"`
	OutageMs float64   `json:"outage_ms,omitempty"`
	Address  string    `json:"address,omitempty"`
	Provider string    `json:"provider,omitempty"`
	PoP      string    `json:"pop,omitempty"`
}

type Summary struct {
	Type         string         `json:"type,omitempty"`
	Target       string         `json:"target"`
	Started      time.Time      `json:"started"`
	Ended        time.Time      `json:"ended"`
	Sent         int            `json:"sent"`
	Failed       int            `json:"failed"`
	Availability float64        `json:"availability"`
	MinMs        float64        `json:"min_ms"`
	AvgMs        float64        `json:"avg_ms"`
	MaxMs        float64        `json:"max_ms"`
	P95Ms        float64        `json:"p95_ms"`
	JitterMs     float64        `json:"jitter_ms"`
	Outcomes     map[string]int `json:"outcomes"`
}

type Report struct {
	Rudeping    string              `json:"rudeping"`
	Target      string              `json:"target"`
	Options     Options             `json:"options"`
	Summary     Summary             `json:"summary"`
	Events      []Event             `json:"events"`
	Probes      []Probe             `json:"probes"`
	LastHeaders map[string][]string `json:"last_headers,omitempty"`
}

var eventKinds = map[stats.EventKind]string{
	stats.Changed:   "changed",
	stats.Recovered: "recovered",
	stats.NewAddr:   "new_address",
	stats.NewPoP:    "new_pop",
	stats.NewCert:   "new_certificate",
}

func ms(d time.Duration) float64 { return math.Round(float64(d)/float64(time.Microsecond)) / 1000 }

func FromResult(r probe.Result, headers bool) Probe {
	p := Probe{
		Seq:       r.Seq,
		At:        r.At,
		OK:        !r.Failed(),
		Status:    r.Status,
		TotalMs:   ms(r.Total),
		Proto:     r.Proto,
		Reused:    r.Reused,
		Size:      r.Size,
		Truncated: r.Truncated,
		Redirects: r.Redirects,
		URL:       r.URL,
		PhasesMs: Phases{
			Redirect: ms(r.Phases[probe.Redirect]),
			DNS:      ms(r.Phases[probe.DNS]),
			Connect:  ms(r.Phases[probe.Connect]),
			TLS:      ms(r.Phases[probe.Handshake]),
			Server:   ms(r.Phases[probe.Wait]),
			Transfer: ms(r.Phases[probe.Transfer]),
		},
	}
	if r.Err != nil {
		p.Error, p.ErrorKind = r.Err.Error(), probe.Classify(r.Err).String()
	}
	if r.Addr.IsValid() {
		p.Remote = r.Addr.String()
	}
	if r.TLS != nil {
		p.TLS = &TLS{
			Version:  tls.VersionName(r.TLS.Version),
			Subject:  r.TLS.Subject,
			Issuer:   r.TLS.Issuer,
			NotAfter: r.TLS.NotAfter,
		}
		if r.TLS.Cipher != 0 {
			p.TLS.Cipher = tls.CipherSuiteName(r.TLS.Cipher)
		}
		if r.TLS.Curve != 0 {
			p.TLS.Curve = r.TLS.Curve.String()
		}
		if r.TLS.VerifyErr != nil {
			p.TLS.VerifyError = r.TLS.VerifyErr.Error()
		}
	}
	if headers {
		p.Headers = Headers(r)
	}
	return p
}

func Headers(r probe.Result) map[string][]string {
	if len(r.Header) == 0 {
		return nil
	}
	out := make(map[string][]string, len(r.Header))
	for k, vs := range r.Header {
		if strings.EqualFold(k, "Set-Cookie") {
			masked := make([]string, len(vs))
			for i, v := range vs {
				name, _, _ := strings.Cut(v, "=")
				masked[i] = name + "=…"
			}
			vs = masked
		}
		out[strings.ToLower(k)] = vs
	}
	return out
}

func outcome(o stats.Outcome) string {
	if o.Status == 0 {
		return o.Kind.String()
	}
	return strconv.Itoa(o.Status)
}

func SummaryOf(target string, st *stats.Stats, started, ended time.Time) Summary {
	s := Summary{Target: target, Started: started, Ended: ended, Sent: st.Sent, Failed: st.Failed, Outcomes: map[string]int{}}
	if a, ok := st.Availability(); ok {
		s.Availability = math.Round(a*100) / 100
	}
	if sum, ok := st.Summary(); ok {
		s.MinMs, s.AvgMs, s.MaxMs, s.P95Ms, s.JitterMs = ms(sum.Min), ms(sum.Avg), ms(sum.Max), ms(sum.P95), ms(sum.Jitter)
	}
	for _, c := range st.Tally() {
		s.Outcomes[outcome(c.Outcome)] += c.N
	}
	return s
}

func eventOf(e stats.Event) Event {
	out := Event{At: e.At, Kind: eventKinds[e.Kind], Seq: e.Result.Seq, Status: e.Result.Status, Failures: e.Failures, OutageMs: ms(e.Outage), Provider: e.Edge.Provider, PoP: e.Edge.PoP}
	if e.Result.Err != nil {
		out.Error = probe.Classify(e.Result.Err).String()
	}
	if e.Addr.IsValid() {
		out.Address = e.Addr.String()
	}
	return out
}

type Recorder struct {
	Version string
	Target  string
	Options Options
	Started time.Time
	path    string
	spool   *os.File
	enc     *json.Encoder
	count   int
	first   time.Time
	err     error
}

func (r *Recorder) Open(path string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".rudeping-*")
	if pe := (*fs.PathError)(nil); errors.As(err, &pe) {
		return &fs.PathError{Op: "open", Path: path, Err: pe.Err}
	}
	if err != nil {
		return err
	}
	os.Remove(f.Name())
	r.path, r.spool, r.enc = path, f, json.NewEncoder(f)
	return nil
}

func (r *Recorder) Add(res probe.Result) {
	if r.count == 0 {
		r.first = res.At
	}
	r.count++
	if r.err == nil {
		r.err = r.enc.Encode(FromResult(res, false))
	}
}

func (r *Recorder) head(st *stats.Stats, ended time.Time) Report {
	started := r.Started
	if r.count > 0 && r.first.Before(started) {
		started = r.first
	}
	out := Report{
		Rudeping: r.Version,
		Target:   r.Target,
		Options:  r.Options,
		Summary:  SummaryOf(r.Target, st, started, ended),
		Events:   []Event{},
		Probes:   []Probe{},
	}
	for _, e := range st.Events {
		out.Events = append(out.Events, eventOf(e))
	}
	if last, ok := st.LastAnswered(); ok {
		out.LastHeaders = Headers(last)
	}
	return out
}

const probesKey = "\n  \"probes\": ["

func (r *Recorder) Write(st *stats.Stats, ended time.Time) error {
	defer func() {
		r.spool.Close()
		os.Remove(r.spool.Name())
	}()
	if r.err != nil {
		return r.err
	}
	if _, err := r.spool.Seek(0, io.SeekStart); err != nil {
		return err
	}
	f, err := os.OpenFile(r.path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	err = r.write(w, st, ended)
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func (r *Recorder) write(w *bufio.Writer, st *stats.Stats, ended time.Time) error {
	data, err := json.MarshalIndent(r.head(st, ended), "", "  ")
	if err != nil {
		return err
	}
	before, after, _ := bytes.Cut(data, []byte(probesKey+"]"))
	w.Write(before)
	w.WriteString(probesKey)
	dec := json.NewDecoder(r.spool)
	var buf bytes.Buffer
	for i := 0; dec.More(); i++ {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		if i > 0 {
			w.WriteString(",")
		}
		buf.Reset()
		if err := json.Indent(&buf, raw, "    ", "  "); err != nil {
			return err
		}
		w.WriteString("\n    ")
		w.Write(buf.Bytes())
	}
	if r.count > 0 {
		w.WriteString("\n  ")
	}
	w.WriteString("]")
	w.Write(after)
	_, err = w.WriteString("\n")
	return err
}
