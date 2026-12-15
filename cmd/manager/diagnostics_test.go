package main

import (
	"context"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

func TestDiagnosticEmptyOAuthAndRedaction(t *testing.T) {
	var calls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "POST" || r.ContentLength != 0 || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Error("credential or unexpected request")
		}
		w.WriteHeader(400)
		fmt.Fprint(w, `{"error":"invalid_request","error_description":"SECRET_SENTINEL","access_token":"SECRET_SENTINEL"}`)
	}))
	defer ts.Close()
	r := runDiagnostic("", diagnosticTarget{"token", "POST", ts.URL, false})
	if r.status != 400 || r.code != "invalid_request" || calls.Load() != 1 || strings.Contains(diagnosticLine(r), "SECRET_SENTINEL") {
		t.Fatal(r)
	}
	if oauthErrorCode("SECRET_SENTINEL") != "" {
		t.Fatal("unsafe error accepted")
	}
}
func TestDiagnosticProxyFailureAndLocalBypass(t *testing.T) {
	var calls atomic.Int32
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "CONNECT" {
			t.Error("unexpected proxy request")
		}
		w.WriteHeader(407)
	}))
	defer p.Close()
	r := runDiagnostic(p.URL, diagnosticTarget{"token", "POST", "https://example.invalid/token", false})
	if r.status != 407 || r.code != "PROXY_CONNECT_REJECTED" || calls.Load() != 1 {
		t.Fatal(r)
	}
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer local.Close()
	r = runDiagnostic(p.URL, diagnosticTarget{"local", "GET", local.URL, true})
	if r.status != 200 || r.code != "" || calls.Load() != 1 {
		t.Fatal(r)
	}
}
func TestDiagnosticNoRedirectAndTLS(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(200) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer redirect.Close()
	r := runDiagnostic("", diagnosticTarget{"login", "GET", redirect.URL, false})
	if r.status != 302 || calls.Load() != 0 {
		t.Fatal(r)
	}
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer tls.Close()
	r = runDiagnostic("", diagnosticTarget{"tls", "GET", tls.URL, false})
	if r.code != "TLS_CERTIFICATE" || calls.Load() != 0 {
		t.Fatal(r)
	}
	for _, v := range []struct {
		err  error
		code string
	}{{context.DeadlineExceeded, "TIMEOUT"}, {syscall.ECONNREFUSED, "ECONNREFUSED"}, {x509.UnknownAuthorityError{}, "TLS_CERTIFICATE"}} {
		if code := networkErrorCode(v.err); code != v.code {
			t.Fatal(code, v.code)
		}
	}
}
func TestOAuthObservation(t *testing.T) {
	c := &child{last: "gateway.started"}
	c.record(`{"event":"manager.oauth.transport","endpoint":"token-v4","status":400,"body":"SECRET_SENTINEL","code":"SECRET_SENTINEL"}`)
	if got := c.oauthStatus(); !strings.Contains(got, "HTTP 400") || strings.Contains(got, "SECRET_SENTINEL") {
		t.Fatal(got)
	}
	old := c.oauthStatus()
	c.record(`{"event":"manager.oauth.transport","endpoint":"SECRET_SENTINEL","status":200}`)
	c.record(`{"event":"manager.oauth.transport","endpoint":"token-v4","code":"SECRET_SENTINEL"}`)
	if c.oauthStatus() != old || c.status() != "gateway.started" {
		t.Fatal("untrusted data or lifecycle changed")
	}
	c.record(`{"event":"manager.oauth.transport","endpoint":"token-standard","code":"ETIMEDOUT"}`)
	if !strings.Contains(c.oauthStatus(), "ETIMEDOUT") {
		t.Fatal(c.oauthStatus())
	}
}
