package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const origin = "http://127.0.0.1:18989"
const keyLabel = "Gemini MCP Manager"
const version = "0.6.3"

type gateway struct {
	base   string
	client *http.Client
	csrf   string
}

func newGateway(base string) *gateway {
	jar, _ := cookiejar.New(nil)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return &gateway{base: base, client: &http.Client{Transport: tr, Jar: jar, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (g *gateway) request(method, path string, data any, key string, out any) error {
	return g.requestContext(context.Background(), method, path, data, key, out)
}
func (g *gateway) requestContext(ctx context.Context, method, path string, data any, key string, out any) error {
	var body io.Reader
	if data != nil {
		b, e := json.Marshal(data)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	r, e := http.NewRequestWithContext(ctx, method, g.base+path, body)
	if e != nil {
		return e
	}
	r.Header.Set("Accept", "application/json, text/event-stream")
	if data != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	if strings.HasPrefix(path, "/admin/api/") {
		r.Header.Set("Origin", g.base)
		if g.csrf != "" {
			r.Header.Set("X-CSRF-Token", g.csrf)
		}
	}
	if path == "/mcp" {
		r.Header.Set("MCP-Protocol-Version", "2025-06-18")
	}
	resp, e := g.client.Do(r)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var failure struct{ Error struct{ Code string } }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&failure)
		if validID(failure.Error.Code) {
			return fmt.Errorf("%s: HTTP %d (%s)", path, resp.StatusCode, failure.Error.Code)
		}
		return fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	if e != nil {
		return e
	}
	if len(raw) > 8<<20 {
		return errors.New("response too large")
	}
	if e = json.Unmarshal(raw, out); e != nil {
		return fmt.Errorf("%s: invalid JSON", path)
	}
	return nil
}
func (g *gateway) session() error {
	var s struct {
		Authenticated bool
		CSRF          string
	}
	if e := g.request("GET", "/admin/api/session", nil, "", &s); e != nil {
		return e
	}
	if !s.Authenticated || s.CSRF == "" {
		return errors.New("admin session unavailable")
	}
	g.csrf = s.CSRF
	return nil
}

type overview struct {
	Ready    bool
	Accounts []struct{ Status, AuthenticationStatus string }
	Settings struct{ MCPEnabled *bool }
}

func (g *gateway) overview() (overview, error) {
	var o overview
	e := g.request("GET", "/admin/api/overview", nil, "", &o)
	return o, e
}
func (g *gateway) key() (string, error) {
	var list struct {
		Keys []struct {
			ID, Label string
			Copyable  *bool
		}
	}
	if e := g.request("GET", "/admin/api/keys", nil, "", &list); e != nil {
		return "", e
	}
	var result struct{ Key string }
	for _, k := range list.Keys {
		if k.Label == keyLabel && (k.Copyable == nil || *k.Copyable) {
			// IDs originate from this gateway. Escape before using a path segment.
			if !validID(k.ID) {
				return "", errors.New("invalid gateway key ID")
			}
			e := g.request("POST", "/admin/api/keys/"+k.ID+"/reveal", map[string]any{}, "", &result)
			if e != nil {
				return "", e
			}
			if result.Key == "" {
				return "", errors.New("empty key")
			}
			return result.Key, nil
		}
	}
	if e := g.request("POST", "/admin/api/keys", map[string]string{"label": keyLabel}, "", &result); e != nil {
		return "", e
	}
	if result.Key == "" {
		return "", errors.New("empty key")
	}
	return result.Key, nil
}
func validID(s string) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}
func (g *gateway) tools(key string) ([]string, error) {
	var init struct {
		Result struct{ ProtocolVersion string }
		Error  json.RawMessage
	}
	if e := g.request("POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "Gemini MCP Manager", "version": version}}}, key, &init); e != nil {
		return nil, e
	}
	if len(init.Error) > 0 && string(init.Error) != "null" || init.Result.ProtocolVersion == "" {
		return nil, errors.New("MCP initialize failed")
	}
	if e := g.request("POST", "/mcp", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, key, nil); e != nil {
		return nil, e
	}
	var list struct {
		Result struct{ Tools []struct{ Name string } }
		Error  json.RawMessage
	}
	if e := g.request("POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}}, key, &list); e != nil {
		return nil, e
	}
	if len(list.Error) > 0 && string(list.Error) != "null" || len(list.Result.Tools) == 0 {
		return nil, errors.New("MCP tools/list failed")
	}
	var names []string
	for _, t := range list.Result.Tools {
		if t.Name != "" {
			names = append(names, t.Name)
		}
	}
	if len(names) == 0 {
		return nil, errors.New("empty tool names")
	}
	return names, nil
}
func httpConfig(base, key string) string {
	return configJSON("mcpServers", map[string]any{"type": "http", "url": base + "/mcp", "headers": map[string]string{"Authorization": "Bearer " + key}})
}

// Codex's user-level TOML accepts literal HTTP headers; no shell environment setup required.
func codexConfig(base, key string) string {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	return "[mcp_servers.gemini]\nurl = " + q(base+"/mcp") + "\nhttp_headers = { Authorization = " + q("Bearer "+key) + " }\nstartup_timeout_sec = 30\ntool_timeout_sec = 330\n"
}
func stdioConfig(base, key, exe string) string {
	return configJSON("mcpServers", map[string]any{"command": exe, "args": []string{"-gateway", base, "-timeout", "5m"}, "env": map[string]string{"GEMINI_GATEWAY_API_KEY": key}})
}
func configJSON(top string, server map[string]any) string {
	b, _ := json.MarshalIndent(map[string]any{top: map[string]any{"gemini": server}}, "", "  ")
	return string(b)
}

type child struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	done  chan struct{}
	ready chan struct{}
	mu    sync.Mutex
	once  sync.Once
	last  string
	oauth string
}

func (c *child) status() string      { c.mu.Lock(); defer c.mu.Unlock(); return c.last }
func (c *child) oauthStatus() string { c.mu.Lock(); defer c.mu.Unlock(); return c.oauth }
func (c *child) record(line string) {
	var v struct {
		Event, Code, Endpoint string
		Status                int
	}
	if json.Unmarshal([]byte(line), &v) != nil || !validEvent(v.Event) {
		return
	}
	if v.Event == "manager.oauth.transport" {
		if observation := safeOAuthObservation(v.Endpoint, v.Status, v.Code); observation != "" {
			c.mu.Lock()
			c.oauth = time.Now().Format("15:04:05") + " / " + observation
			c.mu.Unlock()
		}
		return
	}
	c.mu.Lock()
	c.last = v.Event
	if validID(v.Code) {
		c.last += " / " + v.Code
	}
	c.mu.Unlock()
	if v.Event == "gateway.started" {
		c.once.Do(func() { close(c.ready) })
	}
}
func validEvent(s string) bool { return validID(strings.ReplaceAll(s, ".", "_")) }
func (c *child) stop() {
	if c == nil {
		return
	}
	_ = c.stdin.Close()
	select {
	case <-c.done:
	case <-time.After(10 * time.Second):
		_ = c.cmd.Process.Kill()
		<-c.done
	}
}
func (c *child) alive() bool {
	if c == nil {
		return false
	}
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}
func envFor(data string, parent []string, proxy string) []string {
	// Drop inherited gateway overrides and Node injection flags; preserve ordinary proxy/system environment.
	var env []string
	for _, v := range proxyEnv(parent, proxy) {
		k, _, _ := strings.Cut(v, "=")
		k = strings.ToUpper(k)
		if strings.HasPrefix(k, "GATEWAY_") || k == "PORT" || k == "NODE_OPTIONS" || k == "NODE_PATH" || k == "NODE_TLS_REJECT_UNAUTHORIZED" {
			continue
		}
		env = append(env, v)
	}
	return append(env, "GATEWAY_DATA_DIR="+data, "GATEWAY_HOST=127.0.0.1", "PORT=18989", "GATEWAY_CALLBACK_HOST=127.0.0.1", "GATEWAY_CALLBACK_PORT=18765", "GATEWAY_PUBLIC_ORIGIN="+origin, "GATEWAY_ADMIN_PASSWORD=", "GATEWAY_ALLOW_REMOTE=0")
}
func startChild(root, data string) (*child, error) {
	// Never silently attach to another service already occupying this address.
	l, e := net.Listen("tcp4", "127.0.0.1:18989")
	if e != nil {
		return nil, errors.New("端口 18989 已被占用，请关闭旧版 Gateway 或其他占用程序")
	}
	l.Close()
	node := filepath.Join(root, "runtime", "node.exe")
	dir := filepath.Join(root, "gateway")
	launcher := filepath.Join(dir, "launcher.mjs")
	for _, p := range []string{node, launcher, filepath.Join(dir, "src", "gateway-server.mjs")} {
		if _, e := os.Stat(p); e != nil {
			return nil, errors.New("发布包不完整，请解压全部文件：" + filepath.Base(p))
		}
	}
	// Do not load a user-created .env from the distribution directory.
	if _, e := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(e) {
		return nil, errors.New("gateway 目录包含 .env 或无法检查，请使用原始发布包")
	}
	cmd := exec.Command(node, launcher)
	cmd.Dir = dir
	settings, e := loadNetwork(data)
	if e != nil {
		return nil, e
	}
	proxy, e := settings.resolve(systemProxy)
	if e != nil {
		return nil, e
	}
	cmd.Env = envFor(data, os.Environ(), proxy)
	hideWindow(cmd)
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		stdin.Close()
		return nil, e
	}
	stderr, e := cmd.StderrPipe()
	if e != nil {
		stdin.Close()
		return nil, e
	}
	c := &child{cmd: cmd, stdin: stdin, done: make(chan struct{}), ready: make(chan struct{}), last: "启动中"}
	if e = cmd.Start(); e != nil {
		stdin.Close()
		return nil, e
	}
	var wg sync.WaitGroup
	for _, r := range []io.Reader{stdout, stderr} {
		wg.Add(1)
		go func(r io.Reader) {
			defer wg.Done()
			s := bufio.NewScanner(r)
			s.Buffer(make([]byte, 4096), 1<<20)
			for s.Scan() {
				c.record(s.Text())
			}
			_, _ = io.Copy(io.Discard, r)
		}(r)
	}
	go func() { wg.Wait(); _ = cmd.Wait(); close(c.done) }()
	select {
	case <-c.ready:
		if c.alive() {
			return c, nil
		}
	case <-c.done:
	case <-time.After(30 * time.Second):
	}
	c.stop()
	return nil, fmt.Errorf("Gateway 启动失败：%s", c.status())
}
