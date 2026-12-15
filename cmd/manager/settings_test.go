package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAppearanceSettings(t *testing.T) {
	data := filepath.Join(t.TempDir(), "gateway-state")
	s, e := loadAppearance(data)
	if e != nil || s.Theme != "system" {
		t.Fatal(s, e)
	}
	for _, mode := range themeModes {
		s = appearanceSettings{mode}
		if e = saveAppearance(data, s); e != nil {
			t.Fatal(e)
		}
		got, e := loadAppearance(data)
		if e != nil || got != s {
			t.Fatal(got, e)
		}
		for _, sys := range []bool{true, false} {
			if got.dark(sys) != (mode == "dark" || mode == "system" && sys) {
				t.Fatal(mode, sys)
			}
		}
	}
	if saveAppearance(data, appearanceSettings{"broken"}) == nil {
		t.Fatal("invalid theme saved")
	}
	if e = os.WriteFile(appearancePath(data), []byte(`{"theme":"broken"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if s, e = loadAppearance(data); e == nil || s.Theme != "system" {
		t.Fatal(s, e)
	}
}
func TestNetworkSettings(t *testing.T) {
	data := filepath.Join(t.TempDir(), "gateway-state")
	s, e := loadNetwork(data)
	if e != nil || s.Mode != "direct" {
		t.Fatal(s, e)
	}
	for in, want := range map[string]string{"127.0.0.1:7890": "http://127.0.0.1:7890", " https://proxy.example:443/ ": "https://proxy.example:443", "http://[::1]:7890": "http://[::1]:7890"} {
		got, e := proxyURL(in)
		if e != nil || got != want {
			t.Fatal(in, got, e)
		}
	}
	for _, bad := range []string{"", "socks5://127.0.0.1:1080", "http://user:password@localhost:7890", "http://localhost:0", "http://localhost:65536", "http://localhost:7890/path", "http://LOCALHOST:18989", "http://127.0.0.2:18765", "http://localhost:7890?q=x", "http://localhost:7890#x", "http://a b:12", "http://localhost"} {
		if _, e := proxyURL(bad); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, mode := range []string{"direct", "system", "manual"} {
		s = networkSettings{mode, "127.0.0.1:7890"}
		if e = saveNetwork(data, s); e != nil {
			t.Fatal(e)
		}
		got, e := loadNetwork(data)
		want, _ := s.normalized()
		if e != nil || got != want {
			t.Fatal(got, e)
		}
		p, e := got.resolve(func() (string, error) { return "http://127.0.0.1:7891", nil })
		if e != nil || p != map[string]string{"direct": "", "system": "http://127.0.0.1:7891", "manual": "http://127.0.0.1:7890"}[mode] {
			t.Fatal(p, e)
		}
	}
	if _, e = staticProxy("http=127.0.0.1:7890"); e == nil {
		t.Fatal("wrong scheme mapping")
	}
	if p, e := staticProxy("http=127.0.0.1:7890;https=127.0.0.1:7891"); e != nil || p != "http://127.0.0.1:7891" {
		t.Fatal(p, e)
	}
	if e = os.WriteFile(networkPath(data), []byte(`{"mode":"broken"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = loadNetwork(data); e == nil {
		t.Fatal("invalid mode accepted")
	}
}
func TestProxyIsolation(t *testing.T) {
	parent := []string{"https_proxy=http://wrong:123", "HTTP_PROXY=http://wrong:123", "ALL_PROXY=socks://wrong", "no_proxy=*", "NODE_USE_ENV_PROXY=1", "PATH=ok"}
	for _, p := range []string{"", "http://127.0.0.1:7890"} {
		env := strings.Join(proxyEnv(parent, p), "\n")
		for _, bad := range []string{"wrong", "no_proxy=", "ALL_PROXY", "NODE_USE_ENV_PROXY"} {
			if strings.Contains(env, bad) {
				t.Fatal(env)
			}
		}
		if !strings.Contains(env, "NO_PROXY="+localBypass) || !strings.Contains(env, "PATH=ok") {
			t.Fatal(env)
		}
		if (p != "") != strings.Contains(env, "HTTPS_PROXY=") {
			t.Fatal(env)
		}
	}
	var direct, proxied, connect atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct.Add(1); w.WriteHeader(204) }))
	defer target.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "CONNECT" {
			connect.Add(1)
			w.WriteHeader(407)
			return
		}
		proxied.Add(1)
		w.WriteHeader(204)
	}))
	defer proxy.Close()
	if code, e := probeNetwork("", target.URL); e != nil || code != 204 {
		t.Fatal(code, e)
	}
	if code, e := probeNetwork(proxy.URL, target.URL); e != nil || code != 204 {
		t.Fatal(code, e)
	}
	if _, e := probeNetwork(proxy.URL, "https://example.invalid/"); e == nil || connect.Load() != 1 {
		t.Fatal("CONNECT failure not surfaced", e)
	}
	if direct.Load() != 1 || proxied.Load() != 1 {
		t.Fatal(direct.Load(), proxied.Load())
	}
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("HTTP_PROXY", proxy.URL)
	if newGateway(target.URL).client.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("local API client must bypass proxy")
	}
}
