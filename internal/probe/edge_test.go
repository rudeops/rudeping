package probe

import (
	"net/http"
	"testing"
)

func header(kv ...string) http.Header {
	h := http.Header{}
	for i := 0; i < len(kv); i += 2 {
		h.Add(kv[i], kv[i+1])
	}
	return h
}

func TestDetectEdge(t *testing.T) {
	for _, tc := range []struct {
		h    http.Header
		want Edge
		ok   bool
	}{
		{header("Cf-Ray", "8d2b3f1a9c0e4f21-CDG"), Edge{"Cloudflare", "CDG"}, true},
		{header("X-Amz-Cf-Pop", "CDG50-P2"), Edge{"CloudFront", "CDG"}, true},
		{header("X-Served-By", "cache-fra-etou8220123-FRA, cache-cdg20741-CDG"), Edge{"Fastly", "CDG"}, true},
		{header("X-Vercel-Id", "cdg1::iad1::abcde-1729850000000-0123456789ab"), Edge{"Vercel", "CDG"}, true},
		{header("Server", "Netlify"), Edge{"Netlify", ""}, true},
		{header("Server", "BunnyCDN-DE1-1047"), Edge{"Bunny", ""}, true},
		{header("Server", "nginx"), Edge{}, false},
	} {
		got, ok := DetectEdge(tc.h)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%v : %v %v, attendu %v %v", tc.h, got, ok, tc.want, tc.ok)
		}
	}
}

func TestCacheHit(t *testing.T) {
	for _, tc := range []struct {
		h          http.Header
		hit, known bool
	}{
		{header("Cf-Cache-Status", "HIT"), true, true},
		{header("Cf-Cache-Status", "DYNAMIC"), false, false},
		{header("X-Cache", "MISS, HIT"), true, true},
		{header("X-Cache", "Miss from cloudfront"), false, true},
		{header("Age", "0"), false, true},
		{header("Age", "312"), true, true},
		{header("Server", "nginx"), false, false},
	} {
		hit, known := CacheHit(tc.h)
		if hit != tc.hit || known != tc.known {
			t.Errorf("%v : %v %v, attendu %v %v", tc.h, hit, known, tc.hit, tc.known)
		}
	}
}

func TestAdvertisesHTTP3(t *testing.T) {
	if !AdvertisesHTTP3(header("Alt-Svc", `h3=":443"; ma=86400, h3-29=":443"`)) {
		t.Error("h3 non détecté")
	}
	if AdvertisesHTTP3(header("Alt-Svc", `h2=":443"`)) {
		t.Error("h3 détecté à tort")
	}
}
