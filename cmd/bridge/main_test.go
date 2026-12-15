package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEndpoint(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"http://127.0.0.1:18989", "http://127.0.0.1:18989/mcp"}, {"http://[::1]:18989/mcp/", "http://[::1]:18989/mcp"}, {"https://example.com/prefix", "https://example.com/prefix/mcp"}, {"http://example.com", ""}, {"https://user:secret@example.com", ""}, {"https://example.com?key=secret", ""}, {"https://example.com/#fragment", ""}, {"ftp://localhost", ""}, {"https://example.com/%2fmcp", ""},
	} {
		got, err := endpoint(tc.in)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("endpoint(%q)=%q %v", tc.in, got, err)
		}
	}
}

type harness struct {
	in   *io.PipeWriter
	out  <-chan string
	done <-chan error
}

func start(t *testing.T, s *httptest.Server, timeout time.Duration, parallel int) harness {
	t.Helper()
	r, w := io.Pipe()
	rr, ww := io.Pipe()
	b := newBridge(config{s.URL, "test-key", timeout, parallel}, ww)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	out := make(chan string, 32)
	go func() { done <- b.run(ctx, r); ww.Close() }()
	go func() {
		sc := bufio.NewScanner(rr)
		for sc.Scan() {
			out <- sc.Text()
		}
		close(out)
	}()
	t.Cleanup(func() {
		cancel()
		w.Close()
		r.Close()
		rr.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("bridge did not stop")
		}
	})
	return harness{w, out, done}
}
func (h harness) send(t *testing.T, s string) {
	t.Helper()
	if _, err := fmt.Fprintln(h.in, s); err != nil {
		t.Fatal(err)
	}
}
func (h harness) recv(t *testing.T) string {
	t.Helper()
	select {
	case s, ok := <-h.out:
		if !ok {
			t.Fatal("closed output")
		}
		if !json.Valid([]byte(s)) {
			t.Fatal("invalid stdout JSON")
		}
		return s
	case <-time.After(3 * time.Second):
		t.Fatal("missing response")
		return ""
	}
}
func (h harness) init(t *testing.T) {
	t.Helper()
	h.send(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if !strings.Contains(h.recv(t), `"protocolVersion":"2025-06-18"`) {
		t.Fatal("initialization failed")
	}
	h.send(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
}
func reply(w http.ResponseWriter, id json.RawMessage, result string) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, id, result)
}
func gateway(t *testing.T, fn func(http.ResponseWriter, *http.Request, rpc)) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/mcp" || r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("MCP-Protocol-Version") != "2025-06-18" {
			t.Error("incorrect request headers/path")
			w.WriteHeader(400)
			return
		}
		var m rpc
		if json.NewDecoder(r.Body).Decode(&m) != nil {
			w.WriteHeader(400)
			return
		}
		switch m.Method {
		case "initialize":
			reply(w, m.ID, `{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"mock","version":"1"}}`)
		case "notifications/initialized":
			w.WriteHeader(202)
		default:
			fn(w, r, m)
		}
	}))
	t.Cleanup(s.Close)
	return s
}
func withPath(s *httptest.Server) *httptest.Server { return &httptest.Server{URL: s.URL + "/mcp"} }
func TestLifecycleAndPassthrough(t *testing.T) {
	s := gateway(t, func(w http.ResponseWriter, r *http.Request, m rpc) {
		switch m.Method {
		case "tools/list":
			reply(w, m.ID, `{"tools":[{"name":"future_tool","inputSchema":{"type":"object"}}]}`)
		case "tools/call":
			if !bytes.Contains(m.Params, []byte(`"future_tool"`)) {
				t.Error("arguments lost")
			}
			reply(w, m.ID, `{"content":[{"type":"text","text":"你好 Gemini"}],"isError":true,"structuredContent":{"x":1}}`)
		case "ping":
			reply(w, m.ID, `{}`)
		default:
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32601,"message":"unknown"}}`, m.ID)
		}
	})
	h := start(t, withPath(s), time.Second, 8)
	h.init(t)
	h.send(t, `{"jsonrpc":"2.0","id":"list","method":"tools/list"}`)
	if !strings.Contains(h.recv(t), "future_tool") {
		t.Fatal("dynamic discovery lost")
	}
	h.send(t, `{"jsonrpc":"2.0","id":9007199254740993,"method":"tools/call","params":{"name":"future_tool","arguments":{"prompt":"你好"}}}`)
	res := h.recv(t)
	for _, v := range []string{"9007199254740993", "你好 Gemini", `"isError":true`, `"structuredContent"`} {
		if !strings.Contains(res, v) {
			t.Fatal(res)
		}
	}
	h.send(t, `{"jsonrpc":"2.0","id":"x","method":"unknown"}`)
	if !strings.Contains(h.recv(t), "-32601") {
		t.Fatal("error not preserved")
	}
	h.send(t, `{`)
	if !strings.Contains(h.recv(t), "-32700") {
		t.Fatal("parse error")
	}
	h.send(t, `[]`)
	if !strings.Contains(h.recv(t), "-32600") {
		t.Fatal("invalid request")
	}
	h.send(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if !strings.Contains(h.recv(t), `"result":{}`) {
		t.Fatal("ping failed")
	}
}
func TestCancellationAndConcurrency(t *testing.T) {
	started := make(chan struct{}, 1)
	cancelled := make(chan struct{}, 1)
	s := gateway(t, func(w http.ResponseWriter, r *http.Request, m rpc) {
		if m.Method == "tools/call" {
			started <- struct{}{}
			select {
			case <-r.Context().Done():
				cancelled <- struct{}{}
			case <-time.After(3 * time.Second):
			}
			return
		}
		reply(w, m.ID, `{}`)
	})
	h := start(t, withPath(s), 5*time.Second, 2)
	h.init(t)
	h.send(t, `{"jsonrpc":"2.0","id":"slow","method":"tools/call"}`)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("not started")
	}
	h.send(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if !strings.Contains(h.recv(t), `"id":2`) {
		t.Fatal("parallel request failed")
	}
	h.send(t, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"slow"}}`)
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP context not cancelled")
	}
	h.send(t, `{"jsonrpc":"2.0","id":3,"method":"ping"}`)
	if !strings.Contains(h.recv(t), `"id":3`) {
		t.Fatal("late cancelled response or ping failure")
	}
}
func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request, rpc)
		want    string
	}{
		{"unauthorized", func(w http.ResponseWriter, r *http.Request, m rpc) {
			w.WriteHeader(401)
			fmt.Fprint(w, "secret test-key")
		}, "HTTP 401"},
		{"mismatch", func(w http.ResponseWriter, r *http.Request, m rpc) { reply(w, json.RawMessage(`99`), `{}`) }, "ID mismatch"},
		{"badjson", func(w http.ResponseWriter, r *http.Request, m rpc) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, "{oops")
		}, "invalid gateway JSON-RPC"},
		{"sse", func(w http.ResponseWriter, r *http.Request, m rpc) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {}\n\n")
		}, "SSE is not supported"},
		{"timeout", func(w http.ResponseWriter, r *http.Request, m rpc) { <-r.Context().Done() }, "timed out"},
		{"redirect", func(w http.ResponseWriter, r *http.Request, m rpc) { http.Redirect(w, r, "/other", 307) }, "HTTP 307"},
		{"oversize", func(w http.ResponseWriter, r *http.Request, m rpc) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, strings.Repeat("x", maxResponse+1))
		}, "too large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := gateway(t, tc.handler)
			timeout := time.Second
			if tc.name == "timeout" {
				timeout = 150 * time.Millisecond
			}
			h := start(t, withPath(s), timeout, 1)
			h.init(t)
			h.send(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
			res := h.recv(t)
			if !strings.Contains(res, tc.want) || strings.Contains(res, "test-key") {
				t.Fatalf("unexpected error: %s", res)
			}
		})
	}
}
func TestRedirectDoesNotLeakKey(t *testing.T) {
	var mu sync.Mutex
	called := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { mu.Lock(); called = true; mu.Unlock() }))
	defer target.Close()
	s := gateway(t, func(w http.ResponseWriter, r *http.Request, m rpc) { http.Redirect(w, r, target.URL, 307) })
	h := start(t, withPath(s), time.Second, 1)
	h.init(t)
	h.send(t, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	h.recv(t)
	mu.Lock()
	defer mu.Unlock()
	if called {
		t.Fatal("redirect followed")
	}
}
