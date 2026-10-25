package demo

import (
	"context"
	"crypto/tls"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/rudeops/rudeping/internal/probe"
)

const Target = "https://www.example.com/"

var addrs = [2]netip.AddrPort{
	netip.MustParseAddrPort("203.0.113.42:443"),
	netip.MustParseAddrPort("203.0.113.43:443"),
}

type Source struct {
	Expiry time.Time
}

func New(now time.Time) *Source {
	return &Source{Expiry: now.Truncate(24 * time.Hour).Add(63 * 24 * time.Hour)}
}

func (d *Source) Probe(seq int) probe.Result {
	r := d.Result(seq, time.Now())
	time.Sleep(r.Total)
	return r
}

func (d *Source) Result(seq int, at time.Time) probe.Result {
	rng := rand.New(rand.NewPCG(uint64(seq), 0x72756465))
	ms := func(v float64) time.Duration { return time.Duration(v * float64(time.Millisecond)) }
	r := probe.Result{Seq: seq, At: at}
	if seq%97 == 0 {
		r.Err, r.Total = context.DeadlineExceeded, 10*time.Second
		return r
	}
	sinceMiss := seq % 23
	miss := sinceMiss == 0
	dns := 0.6 + rng.Float64()*1.8
	if seq == 1 {
		dns = 24
	}
	tcp := 14 + rng.Float64()*5
	handshake := tcp*2 + rng.Float64()*6
	wait := 46 + 22*math.Sin(float64(seq)/7) + rng.Float64()*14
	transfer := 3 + rng.Float64()*5
	if miss {
		wait, transfer = 190+rng.Float64()*80, transfer+12
	}
	if seq%41 == 0 {
		wait += 160
	}
	unavailable := seq%67 == 0
	if unavailable {
		wait, transfer = 28+rng.Float64()*6, 0.4
	}
	r.Phases = [probe.NumPhases]time.Duration{0, ms(dns), ms(tcp), ms(handshake), ms(wait), ms(transfer)}
	for _, p := range r.Phases {
		r.Total += p
	}
	cache := "HIT"
	if miss || unavailable {
		cache = "MISS"
	}
	r.Status, r.Proto, r.Size = 200, "HTTP/2.0", 14862
	r.Addr = addrs[rng.IntN(len(addrs))]
	r.Header = http.Header{
		"Accept-Ranges":             {"bytes"},
		"Age":                       {strconv.Itoa(sinceMiss)},
		"Alt-Svc":                   {`h3=":443";ma=86400`},
		"Cache-Control":             {"public, max-age=600"},
		"Content-Encoding":          {"gzip"},
		"Content-Length":            {"14862"},
		"Content-Type":              {"text/html; charset=utf-8"},
		"Date":                      {at.UTC().Format(http.TimeFormat)},
		"Etag":                      {`"6718f2c4-b9a1"`},
		"Server":                    {"nginx"},
		"Strict-Transport-Security": {"max-age=31536000; includeSubDomains"},
		"Vary":                      {"Accept-Encoding"},
		"Via":                       {"1.1 varnish"},
		"X-Cache":                   {cache},
		"X-Cache-Hits":              {strconv.Itoa(sinceMiss)},
		"X-Served-By":               {"cache-cdg20741-CDG"},
		"X-Timer":                   {fmt.Sprintf("S%d.%06d,VS0,VE%d", at.Unix(), at.Nanosecond()/1000, int(wait))},
	}
	if unavailable {
		r.Status, r.Size = 503, 532
		r.Header = http.Header{
			"Content-Length": {"532"},
			"Content-Type":   {"text/html; charset=utf-8"},
			"Date":           r.Header["Date"],
			"Retry-After":    {"30"},
			"Via":            {"1.1 varnish"},
			"X-Cache":        {cache},
			"X-Served-By":    r.Header["X-Served-By"],
		}
	}
	r.TLS = &probe.TLSInfo{
		Version:  tls.VersionTLS13,
		Cipher:   tls.TLS_AES_128_GCM_SHA256,
		Curve:    tls.X25519MLKEM768,
		Subject:  "*.example.com",
		Issuer:   "Let's Encrypt R11",
		NotAfter: d.Expiry,
	}
	return r
}
