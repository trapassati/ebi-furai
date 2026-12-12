package netsafe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"os"
	"syscall"
)

// Describe turns a network error into a short sentence for people: the
// raw text of Go's errors ("Get "https://…": dial tcp: lookup … no such
// host") says nothing to someone reading it on a phone. Errors it does not
// recognize are returned as they are. The sentences are in English and
// are translated by internal/i18n like every other server message.
func Describe(err error) string {
	if err == nil {
		return ""
	}
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalid x509.CertificateInvalidError
	var recordErr tls.RecordHeaderError
	switch {
	case errors.Is(err, ErrBlocked):
		return "address not allowed (private network)"
	case errors.Is(err, ErrTooLarge):
		return "the page is too large"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return "the site did not respond in time"
	case errors.As(err, &dnsErr):
		if dnsErr.IsTimeout || dnsErr.IsTemporary {
			return "the site's name could not be looked up, try again later"
		}
		return "the site's name was not found"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "the site refused the connection"
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return "the site cannot be reached"
	case errors.As(err, &certErr), errors.As(err, &unknownAuth), errors.As(err, &hostErr), errors.As(err, &invalid):
		return "the site's security certificate is not valid"
	case errors.As(err, &recordErr):
		return "the site did not answer with a secure connection"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return "the connection was interrupted"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "the site did not respond in time"
	}
	return err.Error()
}
