package netsafe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"syscall"
	"testing"
)

func TestDescribe(t *testing.T) {
	wrap := func(err error) error { return &url.Error{Op: "Get", URL: "https://example.org/", Err: err} }
	cases := []struct {
		err  error
		want string
	}{
		{wrap(&net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "example.org", IsNotFound: true}}), "the site's name was not found"},
		{wrap(&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}), "the site refused the connection"},
		{wrap(context.DeadlineExceeded), "the site did not respond in time"},
		{fmt.Errorf("x: %w", ErrBlocked), "address not allowed (private network)"},
		{errors.New("something else"), "something else"},
	}
	for _, c := range cases {
		if got := Describe(c.err); got != c.want {
			t.Errorf("Describe(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}
