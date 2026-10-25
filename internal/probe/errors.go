package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"syscall"
)

type ErrKind int

const (
	ErrOther ErrKind = iota
	ErrTimeout
	ErrNotFound
	ErrDNS
	ErrRefused
	ErrReset
	ErrUnreachable
	ErrCertExpired
	ErrCertAuthority
	ErrCertName
	ErrCertInvalid
	ErrTLS
	ErrRedirects
	NumErrKinds
)

var ErrTooManyRedirects = errors.New("too many redirects")

var kindNames = [NumErrKinds]string{
	"other", "timeout", "dns_not_found", "dns", "refused", "reset", "unreachable",
	"cert_expired", "cert_authority", "cert_name", "cert_invalid", "tls", "redirects",
}

func (k ErrKind) String() string { return kindNames[k] }

func Classify(err error) ErrKind {
	var (
		dns       *net.DNSError
		invalid   x509.CertificateInvalidError
		authority x509.UnknownAuthorityError
		hostname  x509.HostnameError
		alert     tls.AlertError
		record    tls.RecordHeaderError
		netErr    net.Error
	)
	switch {
	case err == nil:
		return ErrOther
	case errors.Is(err, ErrTooManyRedirects):
		return ErrRedirects
	case errors.As(err, &dns):
		if dns.IsNotFound {
			return ErrNotFound
		}
		return ErrDNS
	case errors.As(err, &invalid):
		if invalid.Reason == x509.Expired {
			return ErrCertExpired
		}
		return ErrCertInvalid
	case errors.As(err, &authority):
		return ErrCertAuthority
	case errors.As(err, &hostname):
		return ErrCertName
	case errors.Is(err, syscall.ECONNREFUSED):
		return ErrRefused
	case errors.Is(err, syscall.ECONNRESET):
		return ErrReset
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return ErrUnreachable
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded),
		errors.As(err, &netErr) && netErr.Timeout():
		return ErrTimeout
	case errors.As(err, &alert), errors.As(err, &record):
		return ErrTLS
	}
	return ErrOther
}
