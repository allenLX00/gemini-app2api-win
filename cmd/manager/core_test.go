package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminAndMCP(t *testing.T) {
	created := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		if r.URL.Path == "/admin/api/session" {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "test", Path: "/"})
			send(map[string]any{"authenticated": true, "csrf": "csrf"})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/admin/") {
			c, e := r.Cookie("session")
			if e != nil || c.Value != "test" || r.Header.Get("X-CSRF-Token") != "csrf" || r.Header.Get("Origin") == "" {
				t.Error("missing admin auth")
				w.WriteHeader(403)
				return
			}
		}
		switch r.URL.Path {
		case "/admin/api/overview":
			send(map[string]any{"ready": true, "accounts": []any{}, "settings": map[string]bool{"mcpEnabled": true}})
		case "/admin/api/keys":
			if r.Method == "POST" {
				created = true
				send(map[string]string{"id": "k1", "key": "mock-key"})
			} else if created {
				send(map[string]any{"keys": []any{map[string]any{"id": "k1", "label": keyLabel, "copyable": true}}})
			} else {
				send(map[string]any{"keys": []any{}})
			}
		case "/admin/api/keys/k1/reveal":
			send(map[string]string{"key": "mock-key"})
		case "/mcp":
			if r.Header.Get("Authorization") != "Bearer mock-key" {
				w.WriteHeader(401)
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body["method"] {
			case "initialize":
				send(map[string]any{"result": map[string]string{"protocolVersion": "2025-06-18"}})
			case "notifications/initialized":
				w.WriteHeader(202)
			case "tools/list":
				send(map[string]any{"result": map[string]any{"tools": []any{map[string]string{"name": "ask_gemini"}}}})
			default:
				t.Error("unexpected method")
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	g := newGateway(srv.URL)
	if e := g.session(); e != nil {
		t.Fatal(e)
	}
	o, e := g.overview()
	if e != nil || !o.Ready {
		t.Fatal(o, e)
	}
	for i := 0; i < 2; i++ {
		k, e := g.key()
		if e != nil || k != "mock-key" {
			t.Fatal(e, k)
		}
		tools, e := g.tools(k)
		if e != nil || len(tools) != 1 || tools[0] != "ask_gemini" {
			t.Fatal(tools, e)
		}
	}
}
func TestConfigs(t *testing.T) {
	for _, s := range []string{httpConfig(origin, "a\"b"), stdioConfig(origin, "a\"b", `C:\测试\gemini-mcp-bridge.exe`)} {
		var v map[string]any
		if e := json.Unmarshal([]byte(s), &v); e != nil {
			t.Fatal(e)
		}
		if v["mcpServers"] == nil {
			t.Fatal(s)
		}
	}
}
func TestEnvironment(t *testing.T) {
	e := strings.Join(envFor(`C:\state`, []string{"gateway_host=0.0.0.0", "NODE_OPTIONS=--require evil", "Port=9", "HTTPS_PROXY=http://proxy", "PATH=x"}, "http://proxy:7890"), "\n")
	for _, bad := range []string{"0.0.0.0", "--require", "Port=9"} {
		if strings.Contains(e, bad) {
			t.Fatal(e)
		}
	}
	for _, good := range []string{"GATEWAY_HOST=127.0.0.1", "GATEWAY_ALLOW_REMOTE=0", "HTTPS_PROXY=http://proxy", "GATEWAY_DATA_DIR=C:\\state"} {
		if !strings.Contains(e, good) {
			t.Fatal(e)
		}
	}
}
func TestRedirectRejected(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("redirect followed") }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer srv.Close()
	if newGateway(srv.URL).request("GET", "/mcp", nil, "secret", nil) == nil {
		t.Fatal("redirect accepted")
	}
}
func TestMissingRuntime(t *testing.T) {
	root := t.TempDir()
	if _, e := startChild(root, filepath.Join(root, "state")); e == nil {
		t.Fatal("missing runtime accepted")
	}
	_ = os.RemoveAll(root)
}

func TestCodexConfig(t *testing.T) {
	s := codexConfig(origin, "mock-key")
	for _, want := range []string{`[mcp_servers.gemini]`, `url = "http://127.0.0.1:18989/mcp"`, `http_headers = { Authorization = "Bearer mock-key" }`, `tool_timeout_sec = 330`} {
		if !strings.Contains(s, want) {
			t.Fatal(s)
		}
	}
}
