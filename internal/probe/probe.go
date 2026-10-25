package probe

import (
	"crypto/tls"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

type Phase int

const (
	Redirect Phase = iota
	DNS
	Connect
	Handshake
	Wait
	Transfer
	NumPhases
)

type Hop struct {
	Status int    `json:"status"`
	URL    string `json:"url"`
}

type Result struct {
	Seq       int
	At        time.Time
	Phases    [NumPhases]time.Duration
	Total     time.Duration
	Err       error
	Status    int
	Proto     string
	Addr      netip.AddrPort
	Reused    bool
	Redirects []Hop
	URL       string
	Size      int64
	Truncated bool
	Header    http.Header
	TLS       *TLSInfo
}

type TLSInfo struct {
	Version   uint16
	Cipher    uint16
	Curve     tls.CurveID
	Subject   string
	Issuer    string
	NotAfter  time.Time
	VerifyErr error
}

func (r Result) Failed() bool { return r.Err != nil || r.Status >= 500 }

func (r Result) ShortProto() string { return strings.TrimSuffix(r.Proto, ".0") }

func (t TLSInfo) Identity() string {
	return t.Subject + "\n" + t.Issuer + "\n" + t.NotAfter.UTC().Format(time.RFC3339)
}
