package report

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rudeops/rudeping/internal/probe"
	"github.com/rudeops/rudeping/internal/stats"
)

var t0 = time.Date(2026, 10, 25, 11, 42, 0, 0, time.UTC)

func answer(seq int) probe.Result {
	r := probe.Result{
		Seq:    seq,
		At:     t0.Add(time.Duration(seq) * time.Second),
		Status: 200,
		Proto:  "HTTP/2.0",
		Addr:   netip.MustParseAddrPort("203.0.113.42:443"),
		Size:   14862,
		Header: http.Header{"Server": {"nginx"}, "Set-Cookie": {"session=secret; Path=/"}},
		TLS:    &probe.TLSInfo{Version: tls.VersionTLS13, Cipher: tls.TLS_AES_128_GCM_SHA256, Curve: tls.X25519, Subject: "*.example.com"},
	}
	r.Phases[probe.Connect], r.Phases[probe.Wait] = 15250*time.Microsecond, 71*time.Millisecond
	r.Total = r.Phases[probe.Connect] + r.Phases[probe.Wait]
	return r
}

func TestFromResult(t *testing.T) {
	p := FromResult(answer(3), true)
	if !p.OK || p.TotalMs != 86.25 || p.PhasesMs.Connect != 15.25 || p.Remote != "203.0.113.42:443" || p.TLS.Version != "TLS 1.3" || p.TLS.Cipher != "TLS_AES_128_GCM_SHA256" {
		t.Errorf("sonde : %+v %+v", p, p.TLS)
	}
	if got := p.Headers["set-cookie"]; len(got) != 1 || got[0] != "session=…" {
		t.Errorf("cookie non masqué : %v", got)
	}
	failed := FromResult(probe.Result{Seq: 4, Err: context.DeadlineExceeded, Total: 10 * time.Second}, true)
	if failed.OK || failed.ErrorKind != "timeout" || failed.TotalMs != 10000 || failed.TLS != nil || failed.Headers != nil {
		t.Errorf("échec : %+v", failed)
	}
}

func indented(t *testing.T, r Report) []byte {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(data, '\n')
}

func TestWrite(t *testing.T) {
	st := stats.New()
	dir := t.TempDir()
	path := filepath.Join(dir, "rapport.json")
	rec := &Recorder{Version: "0.1.0", Target: "https://www.example.com/", Started: t0, Options: Options{Interval: "1s", Headers: []string{"Authorization"}}}
	if err := rec.Open(path); err != nil {
		t.Fatal(err)
	}
	redirected := answer(3)
	redirected.URL = "https://www.example.com/?a=1&b=<2>"
	results := []probe.Result{answer(1), {Seq: 2, At: t0.Add(2 * time.Second), Err: context.DeadlineExceeded, Total: 10 * time.Second}, redirected}
	for _, r := range results {
		st.Add(r)
		rec.Add(r)
	}
	ended := t0.Add(time.Minute)
	if err := rec.Write(st, ended); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := rec.head(st, ended)
	for _, r := range results {
		want.Probes = append(want.Probes, FromResult(r, false))
	}
	if !bytes.Equal(data, indented(t, want)) {
		t.Errorf("rapport différent de MarshalIndent :\n%s", data)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("fichiers dans le dossier : %v", entries)
	}
	if strings.Contains(string(data), "secret") {
		t.Error("le rapport contient la valeur du cookie")
	}
	var got Report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	s := got.Summary
	if s.Sent != 3 || s.Failed != 1 || s.Availability != 66.67 || s.Outcomes["200"] != 2 || s.Outcomes["timeout"] != 1 || s.MaxMs != 86.25 {
		t.Errorf("résumé : %+v", s)
	}
	if len(got.Probes) != 3 || got.Probes[0].Headers != nil || got.LastHeaders["server"][0] != "nginx" {
		t.Errorf("sondes : %d, en-têtes %v", len(got.Probes), got.LastHeaders)
	}
	if len(got.Events) != 2 || got.Events[0].Kind != "changed" || got.Events[0].Error != "timeout" || got.Events[1].Kind != "recovered" {
		t.Errorf("événements : %+v", got.Events)
	}
}

func TestWriteWithoutProbes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rapport.json")
	rec := &Recorder{Version: "0.1.0", Target: "https://www.example.com/", Started: t0}
	if err := rec.Open(path); err != nil {
		t.Fatal(err)
	}
	st := stats.New()
	if err := rec.Write(st, t0); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, indented(t, rec.head(st, t0))) {
		t.Errorf("rapport vide :\n%s", data)
	}
}

func TestOpenFailsEarly(t *testing.T) {
	rec := &Recorder{}
	if err := rec.Open(filepath.Join(t.TempDir(), "absent", "rapport.json")); err == nil {
		t.Error("erreur attendue pour un dossier inexistant")
	}
}
