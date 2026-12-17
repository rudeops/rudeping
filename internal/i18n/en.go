package i18n

var en = Texts{
	Usage: `Usage: rudeping [options] address

Sends an HTTP request at a regular interval and breaks down every response.

Options:
  -i duration        delay between two probes (1s by default and at least)
  -c count           stops after this many probes
  --timeout duration maximum duration of a probe (10s by default)
  -4, -6             forces IPv4 or IPv6
  -L                 follows redirects
  -k                 accepts an invalid certificate
  -H "Name: value"   adds a header to the request (repeatable)
  --head             sends HEAD instead of GET
  --keepalive        keeps the connection open from one probe to the next
  --json file        writes a JSON report on exit
                     (- : one JSON line per probe, no interface)
  --lang language    interface language: fr or en (system language by default)
  --demo             fake data, no network request
  --version          prints the version, then exits

Keys: space to pause, q to quit.
`,
	Fatal:       "rudeping: %v\n",
	UnknownLang: "unknown language: %q (fr or en)",
	NoTarget:    "give an address to probe, or try --demo",
	OneTarget:   "one address at a time",
	BadURL:      "invalid address: %q",
	BadHeader:   "invalid header: %q (expected: \"Name: value\")",
	BothIP:      "-4 and -6 don't go together",
	BadCount:    "-c expects a positive number",
	BadTimeout:  "--timeout expects a positive duration",
	WriteReport: "writing the report: %w",
	Written:     "JSON report written to %s\n",

	Demo:      "demo mode",
	Paused:    "paused",
	Done:      "done",
	Probe:     "probe %d",
	InFlight:  "probe %d in progress · %s",
	Since:     "up %s",
	Insecure:  "-k: certificate accepted without verification",
	TooSmall:  "enlarge the window to display rudeping · q to quit",
	Keys:      "space pause · q quit",
	PoweredBy: "powered by ",

	Latency:      "RESPONSE TIME",
	Down:         "DOWN",
	DownSince:    "for %s · %s",
	Avg:          "avg",
	P95:          "p95",
	Min:          "min",
	Max:          "max",
	Jitter:       "jitter",
	Waiting:      "waiting for the first response…",
	NoAnswer:     "no response so far",
	Availability: "AVAILABILITY",

	Steps:  "STEPS · LAST PROBE",
	Phases: [6]string{"redirects", "DNS", "TCP", "TLS", "server", "transfer"},
	Reused: "connection reused",

	History: Plural{"HISTORY · %d PROBE", "HISTORY · %d PROBES"},

	Events:    "EVENTS",
	Quiet:     "all quiet",
	Recovered: "back after %s (%s)",
	Failures:  Plural{"%d failure", "%d failures"},
	NewAddr:   "new address %s",
	NewPoP:    "new PoP %s · %s",
	NewCert:   "new certificate · expires %s",

	Response:   "RESPONSE",
	KeyStatus:  "status",
	KeyTarget:  "target",
	KeySize:    "size",
	KeyServer:  "server",
	KeyCDN:     "CDN",
	KeyAddress: "address",
	Errors: [13]string{
		"error",
		"timed out",
		"name not found",
		"DNS resolution failed",
		"connection refused",
		"connection reset by the server",
		"host unreachable",
		"certificate expired",
		"certificate from an unknown authority",
		"certificate issued for another name",
		"invalid certificate",
		"TLS handshake failed",
		"too many redirects",
	},
	ErrorsShort: [13]string{"error", "timeout", "DNS", "DNS", "refused", "reset", "unreachable", "TLS", "TLS", "TLS", "TLS", "TLS", "redirects"},
	FollowHint:  "-L to follow",
	Addresses:   Plural{"%d address seen", "%d addresses seen"},
	Cache:       "cache %s HIT",
	HTTP3:       "HTTP/3 advertised",

	TLS:        "TLS",
	NoTLS:      "none: plain-text connection",
	KeyVersion: "version",
	KeyCipher:  "cipher",
	KeyCert:    "certificate",
	KeyExpiry:  "expiry",
	In:         "in %s",
	ExpiresIn:  "expires in %s",
	ExpiredFor: "expired %s ago",
	Unverified: "not verified: %s",
	DateLayout: "2006-01-02",
	TimeLayout: "15:04:05",

	Headers:      "HEADERS",
	Changed:      "changed since the previous probe",
	ChangedShort: "changed",
	More:         Plural{"+ %d more", "+ %d more"},

	StatsHead: "--- %s rudeping statistics ---",
	Sent:      Plural{"%d probe sent", "%d probes sent"},
	Succeeded: Plural{"%d succeeded", "%d succeeded"},
	FailedPct: "%s failed",
	Took:      "time %s",
	Times:     "time min/avg/max/p95/jitter = %s/%s/%s/%s/%s ms",

	SpanDays:       "%d d",
	SpanHours:      "%d h",
	ElapsedDays:    "%dd %dh",
	ElapsedHours:   "%dh %02dm",
	ElapsedMinutes: "%dm %02ds",
	Bytes:          [4]string{"B", "kB", "MB", "GB"},
	Ms:             "ms",
	Seconds:        "%s s",
	Decimal:        ".",
	Percent:        "%",
}
