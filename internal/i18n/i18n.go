package i18n

import (
	"fmt"
	"os"
	"strings"
)

type Plural struct{ One, Other string }

type Texts struct {
	Usage       string
	Fatal       string
	UnknownLang string
	NoTarget    string
	OneTarget   string
	BadURL      string
	BadHeader   string
	BothIP      string
	BadCount    string
	BadTimeout  string
	WriteReport string
	Written     string

	Demo      string
	Paused    string
	Done      string
	Probe     string
	InFlight  string
	Since     string
	Insecure  string
	TooSmall  string
	Keys      string
	PoweredBy string

	Latency      string
	Down         string
	DownSince    string
	Avg          string
	P95          string
	Min          string
	Max          string
	Jitter       string
	Waiting      string
	NoAnswer     string
	Availability string

	Steps  string
	Phases [6]string
	Reused string

	History Plural

	Events    string
	Quiet     string
	Recovered string
	Failures  Plural
	NewAddr   string
	NewPoP    string
	NewCert   string

	Response    string
	KeyStatus   string
	KeyTarget   string
	KeySize     string
	KeyServer   string
	KeyCDN      string
	KeyAddress  string
	Errors      [13]string
	ErrorsShort [13]string
	FollowHint  string
	Addresses   Plural
	Cache       string
	HTTP3       string

	TLS        string
	NoTLS      string
	KeyVersion string
	KeyCipher  string
	KeyCert    string
	KeyExpiry  string
	In         string
	ExpiresIn  string
	ExpiredFor string
	Unverified string
	DateLayout string
	TimeLayout string

	Headers      string
	Changed      string
	ChangedShort string
	More         Plural

	StatsHead string
	Sent      Plural
	Succeeded Plural
	FailedPct string
	Took      string
	Times     string

	SpanDays, SpanHours                       string
	ElapsedDays, ElapsedHours, ElapsedMinutes string
	Bytes                                     [4]string
	Ms                                        string
	Seconds                                   string
	Decimal                                   string
	Percent                                   string
	zeroIsOne                                 bool
}

var T = detect()

func detect() *Texts {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			if strings.HasPrefix(v, "fr") {
				return &fr
			}
			return &en
		}
	}
	return &en
}

func Set(code string) error {
	switch strings.ToLower(code) {
	case "fr":
		T = &fr
	case "en":
		T = &en
	default:
		return fmt.Errorf(T.UnknownLang, code)
	}
	return nil
}

func (t *Texts) Pick(n int, p Plural) string {
	if n == 1 || n == 0 && t.zeroIsOne {
		return p.One
	}
	return p.Other
}
