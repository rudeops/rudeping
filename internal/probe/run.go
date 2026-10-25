package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	DefaultTimeout = 10 * time.Second
	MaxBody        = 10_000_000
	maxRedirects   = 10
)

type Config struct {
	URL       string
	Head      bool
	Header    http.Header
	Timeout   time.Duration
	Follow    bool
	Insecure  bool
	KeepAlive bool
	Family    string
	UserAgent string
	MaxBody   int64
}

type Prober struct {
	cfg       Config
	transport *http.Transport
}

func New(cfg Config) *Prober {
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.MaxBody <= 0 {
		cfg.MaxBody = MaxBody
	}
	p := &Prober{cfg: cfg}
	if cfg.KeepAlive {
		p.transport = p.newTransport()
	}
	return p
}

func (p *Prober) newTransport() *http.Transport {
	dialer := &net.Dialer{}
	network := "tcp" + p.cfg.Family
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
		TLSClientConfig:    &tls.Config{InsecureSkipVerify: p.cfg.Insecure},
		ForceAttemptHTTP2:  true,
		DisableKeepAlives:  !p.cfg.KeepAlive,
		DisableCompression: true,
	}
}

func (p *Prober) Run(seq int) Result {
	start := time.Now()
	r := Result{Seq: seq, At: start}
	transport := p.transport
	if transport == nil {
		transport = p.newTransport()
		defer transport.CloseIdleConnections()
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.cfg.Timeout)
	defer cancel()
	tl := &timeline{start: start}
	method := http.MethodGet
	if p.cfg.Head {
		method = http.MethodHead
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, tl.trace()), method, p.cfg.URL, nil)
	if err != nil {
		r.Err, r.Total = err, time.Since(start)
		return r
	}
	p.prepare(req)
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if !p.cfg.Follow {
				return http.ErrUseLastResponse
			}
			if len(via) > maxRedirects {
				return ErrTooManyRedirects
			}
			r.Redirects = append(r.Redirects, Hop{Status: next.Response.StatusCode, URL: next.URL.String()})
			tl.hop()
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		end := time.Now()
		r.Err, r.Total, r.Phases = err, end.Sub(start), tl.phases(end, false)
		r.Addr, r.Reused = tl.remote()
		return r
	}
	defer resp.Body.Close()
	n, err := io.Copy(io.Discard, io.LimitReader(resp.Body, p.cfg.MaxBody+1))
	end := time.Now()
	r.Total, r.Phases = end.Sub(start), tl.phases(end, err == nil)
	r.Err = err
	r.Status, r.Proto, r.Header = resp.StatusCode, resp.Proto, resp.Header
	r.Size, r.Truncated = min(n, p.cfg.MaxBody), n > p.cfg.MaxBody
	r.Addr, r.Reused = tl.remote()
	if len(r.Redirects) > 0 {
		r.URL = resp.Request.URL.String()
	}
	r.TLS = tlsInfo(resp.TLS, resp.Request.URL.Hostname(), p.cfg.Insecure)
	return r
}

func (p *Prober) prepare(req *http.Request) {
	req.Header.Set("User-Agent", p.cfg.UserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Encoding", "gzip, br, zstd")
	for k, vs := range p.cfg.Header {
		if strings.EqualFold(k, "Host") {
			req.Host = vs[len(vs)-1]
			continue
		}
		req.Header[k] = vs
	}
}

func tlsInfo(cs *tls.ConnectionState, host string, insecure bool) *TLSInfo {
	if cs == nil {
		return nil
	}
	info := &TLSInfo{Version: cs.Version, Cipher: cs.CipherSuite, Curve: cs.CurveID}
	if len(cs.PeerCertificates) == 0 {
		return info
	}
	leaf := cs.PeerCertificates[0]
	info.Subject = leaf.Subject.CommonName
	if info.Subject == "" && len(leaf.DNSNames) > 0 {
		info.Subject = leaf.DNSNames[0]
	}
	info.Issuer = issuerName(leaf.Issuer.Organization, leaf.Issuer.CommonName)
	info.NotAfter = leaf.NotAfter
	if insecure {
		pool := x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			pool.AddCert(c)
		}
		_, info.VerifyErr = leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: pool})
	}
	return info
}

func issuerName(orgs []string, cn string) string {
	if len(orgs) == 0 || orgs[0] == "" {
		return cn
	}
	if brand, _, _ := strings.Cut(orgs[0], " "); strings.Contains(cn, brand) {
		return cn
	}
	return strings.TrimSpace(orgs[0] + " " + cn)
}

type timeline struct {
	mu                                    sync.Mutex
	start, hopAt                          time.Time
	dnsDone, connDone, tlsDone, firstByte time.Time
	addr                                  netip.AddrPort
	reused                                bool
}

func (t *timeline) trace() *httptrace.ClientTrace {
	mark := func(at *time.Time) {
		t.mu.Lock()
		defer t.mu.Unlock()
		if at.IsZero() {
			*at = time.Now()
		}
	}
	return &httptrace.ClientTrace{
		DNSDone: func(httptrace.DNSDoneInfo) { mark(&t.dnsDone) },
		ConnectStart: func(_, addr string) {
			if a, _ := t.remote(); !a.IsValid() {
				t.setAddr(addr)
			}
		},
		ConnectDone: func(_, addr string, err error) {
			if err == nil {
				mark(&t.connDone)
				t.setAddr(addr)
			}
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err == nil {
				mark(&t.tlsDone)
			}
		},
		GotConn: func(info httptrace.GotConnInfo) {
			t.setAddr(info.Conn.RemoteAddr().String())
			t.mu.Lock()
			defer t.mu.Unlock()
			t.reused = info.Reused
		},
		GotFirstResponseByte: func() { mark(&t.firstByte) },
	}
}

func (t *timeline) setAddr(s string) {
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.addr = netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())
}

func (t *timeline) hop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hopAt = time.Now()
	t.dnsDone, t.connDone, t.tlsDone, t.firstByte = time.Time{}, time.Time{}, time.Time{}, time.Time{}
}

func (t *timeline) remote() (netip.AddrPort, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.addr, t.reused
}

func (t *timeline) phases(end time.Time, complete bool) [NumPhases]time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out [NumPhases]time.Duration
	at := t.start
	step := func(p Phase, next time.Time) {
		if !next.IsZero() && next.After(at) {
			out[p], at = next.Sub(at), next
		}
	}
	step(Redirect, t.hopAt)
	step(DNS, t.dnsDone)
	step(Connect, t.connDone)
	step(Handshake, t.tlsDone)
	step(Wait, t.firstByte)
	if complete {
		step(Transfer, end)
	}
	return out
}
