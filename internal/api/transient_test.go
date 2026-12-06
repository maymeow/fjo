package api

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/maymeow/fjo/internal/fjoerr"
)

func TestIsTransientClassifiesErrors(t *testing.T) {
	refused := &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"connection refused", classifyTransport(refused, "forge.example"), true},
		{"untrusted certificate", classifyTransport(&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, "forge.example"), false},
		{"certificate for another host", classifyTransport(x509.HostnameError{Host: "forge.example"}, "forge.example"), false},
		{"invalid certificate", classifyTransport(x509.CertificateInvalidError{Reason: x509.Expired}, "forge.example"), false},
		{"server error", fjoerr.New(fjoerr.KindUnavailable, "HTTP 503"), true},
		{"not found", fjoerr.New(fjoerr.KindNotFound, "no"), false},
		{"no error", nil, false},
	}
	for _, tc := range cases {
		if got := IsTransient(tc.err); got != tc.want {
			t.Errorf("%s: IsTransient = %v, want %v (%v)", tc.name, got, tc.want, tc.err)
		}
	}
}

func TestIsTransientForRealResponses(t *testing.T) {
	for status, want := range map[int]bool{
		http.StatusInternalServerError: true, http.StatusServiceUnavailable: true,
		http.StatusNotFound: false, http.StatusForbidden: false,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "no", status)
		}))
		c, err := New(Options{BaseURL: srv.URL + "/api/v1", MaxRetries: -1})
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.GetRun(t.Context(), "org", "project", 1)
		srv.Close()
		if got := IsTransient(err); got != want {
			t.Errorf("HTTP %d: IsTransient = %v, want %v (%v)", status, got, want, err)
		}
	}
}

func TestAnUntrustedCertificateIsNeitherRetriedNorTransient(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	t.Cleanup(srv.Close)
	c, err := New(Options{BaseURL: srv.URL + "/api/v1", MaxRetries: 3})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetRun(t.Context(), "org", "project", 1)
	if err == nil {
		t.Fatal("the certificate of the test server is not trusted, the request must fail")
	}
	if fjoerr.KindOf(err) != fjoerr.KindUnavailable || IsTransient(err) || requests.Load() != 0 {
		t.Errorf("kind %v, transient %v, %d requests reached the handler (%v)", fjoerr.KindOf(err), IsTransient(err), requests.Load(), err)
	}
}
