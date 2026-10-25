package probe

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func local(url string) string { return strings.Replace(url, "127.0.0.1", "localhost", 1) }

func sum(r Result) time.Duration {
	var s time.Duration
	for _, p := range r.Phases {
		s += p
	}
	return s
}

func TestRunMeasuresEveryStep(t *testing.T) {
	var seen http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		time.Sleep(20 * time.Millisecond)
		w.Header().Set("X-Cache", "HIT")
		fmt.Fprint(w, strings.Repeat("rude", 1000))
	}))
	defer srv.Close()
	r := New(Config{URL: local(srv.URL) + "/", UserAgent: "rudeping/test", Header: http.Header{"X-Essai": {"1"}}}).Run(7)
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	if r.Seq != 7 || r.Status != 200 || r.Proto != "HTTP/1.1" || r.Size != 4000 || r.Header.Get("X-Cache") != "HIT" {
		t.Errorf("réponse : %+v", r)
	}
	if r.Phases[Connect] <= 0 || r.Phases[Wait] < 20*time.Millisecond || r.Phases[Handshake] != 0 || r.Phases[Redirect] != 0 {
		t.Errorf("étapes : %v", r.Phases)
	}
	if sum(r) != r.Total {
		t.Errorf("étapes %s, total %s", sum(r), r.Total)
	}
	if !r.Addr.Addr().IsLoopback() || r.Reused || r.TLS != nil {
		t.Errorf("connexion : %v réutilisée=%v tls=%v", r.Addr, r.Reused, r.TLS)
	}
	if seen.Get("User-Agent") != "rudeping/test" || seen.Get("Accept-Encoding") != "gzip, br, zstd" || seen.Get("X-Essai") != "1" {
		t.Errorf("en-têtes envoyés : %v", seen)
	}
}

func redirector(hops int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var n int
		fmt.Sscanf(r.URL.Path, "/%d", &n)
		if n < hops {
			http.Redirect(w, r, fmt.Sprintf("/%d", n+1), http.StatusMovedPermanently)
			return
		}
		fmt.Fprint(w, "arrivé")
	}))
}

func TestRunRedirects(t *testing.T) {
	srv := redirector(2)
	defer srv.Close()
	r := New(Config{URL: srv.URL + "/0"}).Run(1)
	if r.Err != nil || r.Status != 301 || r.Header.Get("Location") != "/1" || len(r.Redirects) != 0 {
		t.Errorf("sans -L : %d %q %v %v", r.Status, r.Header.Get("Location"), r.Redirects, r.Err)
	}
	r = New(Config{URL: srv.URL + "/0", Follow: true}).Run(1)
	if r.Err != nil || r.Status != 200 || len(r.Redirects) != 2 || r.URL != srv.URL+"/2" || r.Redirects[0].Status != 301 {
		t.Errorf("avec -L : %d %v %q %v", r.Status, r.Redirects, r.URL, r.Err)
	}
	if r.Phases[Redirect] <= 0 || sum(r) != r.Total {
		t.Errorf("étapes : %v, total %s", r.Phases, r.Total)
	}
	ten := redirector(10)
	defer ten.Close()
	if r := New(Config{URL: ten.URL + "/0", Follow: true}).Run(1); r.Err != nil || len(r.Redirects) != 10 {
		t.Errorf("10 redirections : %d suivies, %v", len(r.Redirects), r.Err)
	}
	loop := redirector(50)
	defer loop.Close()
	if r := New(Config{URL: loop.URL + "/0", Follow: true}).Run(1); Classify(r.Err) != ErrRedirects {
		t.Errorf("boucle : %v", r.Err)
	}
}

func TestRunKeepAlive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	defer srv.Close()
	fresh := New(Config{URL: srv.URL})
	if a, b := fresh.Run(1), fresh.Run(2); a.Reused || b.Reused || b.Phases[Connect] == 0 {
		t.Errorf("sans keepalive : %v %v", a.Reused, b.Reused)
	}
	kept := New(Config{URL: srv.URL, KeepAlive: true})
	if a, b := kept.Run(1), kept.Run(2); a.Reused || !b.Reused || b.Phases[Connect] != 0 || b.Phases[DNS] != 0 {
		t.Errorf("keepalive : %v %v %v", a.Reused, b.Reused, b.Phases)
	}
}

func TestRunTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	defer srv.Close()
	r := New(Config{URL: srv.URL}).Run(1)
	if Classify(r.Err) != ErrCertAuthority {
		t.Errorf("certificat de test accepté sans -k : %v", r.Err)
	}
	if !r.Addr.IsValid() {
		t.Errorf("adresse perdue après l'échec TLS")
	}
	r = New(Config{URL: srv.URL, Insecure: true}).Run(1)
	if r.Err != nil || r.TLS == nil || r.Phases[Handshake] <= 0 || r.Proto != "HTTP/1.1" {
		t.Fatalf("-k : %v %+v", r.Err, r.TLS)
	}
	if Classify(r.TLS.VerifyErr) != ErrCertAuthority || r.TLS.NotAfter.IsZero() || r.TLS.Version == 0 {
		t.Errorf("-k : %+v", r.TLS)
	}
}

func TestRunHTTP2(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	if r := New(Config{URL: srv.URL, Insecure: true}).Run(1); r.Err != nil || r.Proto != "HTTP/2.0" || r.Phases[Wait] <= 0 {
		t.Errorf("HTTP/2 : %q %v %v", r.Proto, r.Phases, r.Err)
	}
}

func TestRunFailures(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer slow.Close()
	if r := New(Config{URL: slow.URL, Timeout: 100 * time.Millisecond}).Run(1); Classify(r.Err) != ErrTimeout || r.Total < 100*time.Millisecond {
		t.Errorf("délai : %v en %s", r.Err, r.Total)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	if r := New(Config{URL: "http://" + addr}).Run(1); Classify(r.Err) != ErrRefused || r.Addr.String() != addr {
		t.Errorf("connexion refusée : %v sur %v", r.Err, r.Addr)
	}
}

func TestRunHeadAndTruncation(t *testing.T) {
	var method, host string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, host = r.Method, r.Host
		fmt.Fprint(w, strings.Repeat("x", 5000))
	}))
	defer srv.Close()
	if r := New(Config{URL: srv.URL, Head: true, Header: http.Header{"Host": {"www.example.com"}}}).Run(1); r.Err != nil || r.Size != 0 || method != "HEAD" || host != "www.example.com" {
		t.Errorf("HEAD : %s %s %d %v", method, host, r.Size, r.Err)
	}
	if r := New(Config{URL: srv.URL, MaxBody: 1000}).Run(1); r.Err != nil || r.Size != 1000 || !r.Truncated {
		t.Errorf("troncature : %d %v %v", r.Size, r.Truncated, r.Err)
	}
}

func TestIssuerName(t *testing.T) {
	for _, tc := range []struct {
		orgs     []string
		cn, want string
	}{
		{[]string{"Let's Encrypt"}, "YR2", "Let's Encrypt YR2"},
		{[]string{"Google Trust Services"}, "WR2", "Google Trust Services WR2"},
		{[]string{"Sectigo Limited"}, "Sectigo Public Server Authentication CA DV E36", "Sectigo Public Server Authentication CA DV E36"},
		{[]string{"DigiCert Inc"}, "DigiCert Global G2 TLS RSA SHA256 2020 CA1", "DigiCert Global G2 TLS RSA SHA256 2020 CA1"},
		{nil, "intranet.example.com", "intranet.example.com"},
	} {
		if got := issuerName(tc.orgs, tc.cn); got != tc.want {
			t.Errorf("%v %q : %q, attendu %q", tc.orgs, tc.cn, got, tc.want)
		}
	}
}
