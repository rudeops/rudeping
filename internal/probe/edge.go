package probe

import (
	"net/http"
	"strconv"
	"strings"
)

type Edge struct {
	Provider string
	PoP      string
}

func DetectEdge(h http.Header) (Edge, bool) {
	server := strings.ToLower(h.Get("Server"))
	switch {
	case h.Get("Cf-Ray") != "":
		return Edge{"Cloudflare", afterLast(h.Get("Cf-Ray"), "-")}, true
	case h.Get("X-Amz-Cf-Pop") != "":
		return Edge{"CloudFront", popCode(h.Get("X-Amz-Cf-Pop"))}, true
	case strings.HasPrefix(h.Get("X-Served-By"), "cache-"):
		return Edge{"Fastly", afterLast(lastValue(h.Get("X-Served-By")), "-")}, true
	case h.Get("X-Vercel-Id") != "":
		return Edge{"Vercel", popCode(h.Get("X-Vercel-Id"))}, true
	case h.Get("X-Nf-Request-Id") != "" || server == "netlify":
		return Edge{"Netlify", ""}, true
	case h.Get("X-Azure-Ref") != "":
		return Edge{"Azure Front Door", ""}, true
	case strings.HasPrefix(server, "akamai"):
		return Edge{"Akamai", ""}, true
	case strings.HasPrefix(server, "bunnycdn"):
		return Edge{"Bunny", ""}, true
	}
	return Edge{}, false
}

func CacheHit(h http.Header) (hit, known bool) {
	for _, key := range []string{"Cf-Cache-Status", "X-Vercel-Cache", "X-Cache"} {
		if v := strings.ToUpper(h.Get(key)); v != "" {
			v = strings.TrimSpace(lastValue(v))
			switch {
			case strings.HasPrefix(v, "HIT"), strings.HasPrefix(v, "STALE"), strings.HasPrefix(v, "REVALIDATED"):
				return true, true
			case strings.HasPrefix(v, "MISS"), strings.HasPrefix(v, "EXPIRED"):
				return false, true
			}
		}
	}
	if age, err := strconv.Atoi(h.Get("Age")); err == nil {
		return age > 0, true
	}
	return false, false
}

func AdvertisesHTTP3(h http.Header) bool {
	for _, v := range h.Values("Alt-Svc") {
		for part := range strings.SplitSeq(v, ",") {
			if strings.HasPrefix(strings.TrimSpace(part), "h3") {
				return true
			}
		}
	}
	return false
}

func lastValue(s string) string {
	return strings.TrimSpace(afterLast(s, ","))
}

func afterLast(s, sep string) string {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[i+len(sep):]
	}
	return s
}

func popCode(s string) string {
	letters := 0
	for _, r := range s {
		if r < 'A' || r > 'Z' && r < 'a' || r > 'z' {
			break
		}
		letters++
	}
	if letters < 3 {
		return ""
	}
	return strings.ToUpper(s[:3])
}
