package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"
)

func wrap(err error) error {
	return &url.Error{Op: "Get", URL: "https://www.example.com/", Err: err}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want ErrKind
	}{
		{wrap(context.DeadlineExceeded), ErrTimeout},
		{wrap(&net.OpError{Op: "read", Err: os.ErrDeadlineExceeded}), ErrTimeout},
		{wrap(&net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "www.example.invalid", IsNotFound: true}}), ErrNotFound},
		{wrap(&net.OpError{Op: "dial", Err: &net.DNSError{Err: "i/o timeout", Name: "www.example.com", IsTimeout: true}}), ErrDNS},
		{wrap(&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}), ErrRefused},
		{wrap(&net.OpError{Op: "read", Err: os.NewSyscallError("read", syscall.ECONNRESET)}), ErrReset},
		{wrap(&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ENETUNREACH)}), ErrUnreachable},
		{wrap(&tls.CertificateVerificationError{Err: x509.CertificateInvalidError{Reason: x509.Expired}}), ErrCertExpired},
		{wrap(&tls.CertificateVerificationError{Err: x509.CertificateInvalidError{Reason: x509.NotAuthorizedToSign}}), ErrCertInvalid},
		{wrap(&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}), ErrCertAuthority},
		{wrap(&tls.CertificateVerificationError{Err: x509.HostnameError{Host: "intranet.example.com"}}), ErrCertName},
		{wrap(tls.AlertError(40)), ErrTLS},
		{wrap(ErrTooManyRedirects), ErrRedirects},
		{wrap(errors.New("EOF")), ErrOther},
	} {
		if got := Classify(tc.err); got != tc.want {
			t.Errorf("%v : %d, attendu %d", tc.err, got, tc.want)
		}
	}
}
