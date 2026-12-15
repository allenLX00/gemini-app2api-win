package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"
)

const version = "0.1.0"
const maxMessage = 32 << 20
const maxResponse = 8 << 20
const maxPending = 8

type rpc struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type config struct {
	endpoint, key string
	timeout       time.Duration
	parallel      int
}

func endpoint(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("invalid gateway URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("gateway URL must use HTTP or HTTPS")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if u.Scheme == "http" && !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
		return "", errors.New("non-loopback gateway requires HTTPS")
	}
	// Do not accept ambiguous percent-encoded paths or arbitrary endpoints.
	if u.RawPath != "" {
		return "", errors.New("encoded gateway path is not supported")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/mcp") {
		u.Path += "/mcp"
	}
	return u.String(), nil
}

func newClient(timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyFromEnvironment
	tr.ResponseHeaderTimeout = timeout
	return &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func rpcError(id json.RawMessage, code int, message string) []byte {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	e, _ := json.Marshal(struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Error   struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{"2.0", id, struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}{code, message}})
	return e
}

// canonicalID preserves number precision and normalizes escaped string IDs.
func canonicalID(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return "", false
	}
	switch x := v.(type) {
	case string:
		return "s:" + x, true
	case json.Number:
		return "n:" + x.String(), true
	default:
		return "", false
	}
}

func protocolVersion(v string) bool {
	return v == "2025-06-18" || v == "2025-03-26" || v == "2024-11-05"
}

type bridge struct {
	cfg      config
	client   *http.Client
	out      io.Writer
	outputMu sync.Mutex
	stateMu  sync.Mutex
	active   map[string]context.CancelFunc
	protocol string
	slots    chan struct{}
	pending  chan struct{}
	wg       sync.WaitGroup
	stop     context.CancelFunc
}

func newBridge(c config, out io.Writer) *bridge {
	return &bridge{cfg: c, client: newClient(c.timeout), out: out, active: make(map[string]context.CancelFunc), slots: make(chan struct{}, c.parallel), pending: make(chan struct{}, maxPending)}
}
func (b *bridge) write(p []byte) {
	if len(p) == 0 {
		return
	}
	var compact bytes.Buffer
	if json.Compact(&compact, p) != nil {
		return
	}
	b.outputMu.Lock()
	defer b.outputMu.Unlock()
	if _, err := b.out.Write(append(compact.Bytes(), '\n')); err != nil {
		if b.stop != nil {
			b.stop()
		}
	}
}
func (b *bridge) currentVersion() string {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	return b.protocol
}

// upstream accepts the documented JSON-only endpoint, not a generic SSE server.
// No retries: a repeated tools/call may consume quota or duplicate side effects.
func (b *bridge) upstream(ctx context.Context, raw []byte, msg rpc) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.cfg.endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("cannot create gateway request")
	}
	req.Header.Set("Authorization", "Bearer "+b.cfg.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	v := b.currentVersion()
	if v == "" {
		v = "2025-06-18"
	}
	req.Header.Set("MCP-Protocol-Version", v)
	res, err := b.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("gateway connection failed or timed out")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("gateway HTTP %d", res.StatusCode)
	}
	if len(msg.ID) == 0 {
		return nil, nil
	}
	if res.StatusCode == http.StatusAccepted || res.StatusCode == http.StatusNoContent {
		return nil, errors.New("gateway returned no JSON-RPC response")
	}
	if !strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "application/json") {
		return nil, errors.New("gateway response is not JSON; SSE is not supported by this bridge")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return nil, errors.New("cannot read gateway response")
	}
	if len(data) > maxResponse {
		return nil, errors.New("gateway response too large")
	}
	var reply rpc
	if json.Unmarshal(data, &reply) != nil || reply.JSONRPC != "2.0" || reply.Method != "" || (len(reply.Result) == 0) == (len(reply.Error) == 0) {
		return nil, errors.New("invalid gateway JSON-RPC response")
	}
	a, ok := canonicalID(msg.ID)
	z, ok2 := canonicalID(reply.ID)
	if !ok || !ok2 || a != z {
		return nil, errors.New("gateway response ID mismatch")
	}
	if msg.Method == "initialize" && len(reply.Result) > 0 {
		var r struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if json.Unmarshal(reply.Result, &r) != nil || !protocolVersion(r.ProtocolVersion) {
			return nil, errors.New("gateway negotiated an unsupported MCP version")
		}
		b.stateMu.Lock()
		b.protocol = r.ProtocolVersion
		b.stateMu.Unlock()
	}
	return data, nil
}

func (b *bridge) handle(ctx context.Context, line []byte) {
	if !json.Valid(line) {
		b.write(rpcError(nil, -32700, "Parse error"))
		return
	}
	var msg rpc
	if json.Unmarshal(line, &msg) != nil || msg.JSONRPC != "2.0" || msg.Method == "" || len(msg.Result) > 0 || len(msg.Error) > 0 {
		b.write(rpcError(nil, -32600, "Invalid Request"))
		return
	}
	id, hasID := canonicalID(msg.ID)
	if len(msg.ID) > 0 && !hasID {
		b.write(rpcError(nil, -32600, "Invalid request ID"))
		return
	}
	if len(msg.Params) > 0 {
		p := bytes.TrimSpace(msg.Params)
		if p[0] != '{' && p[0] != '[' {
			if hasID {
				b.write(rpcError(msg.ID, -32602, "Invalid params"))
			}
			return
		}
	}
	if msg.Method == "notifications/cancelled" && !hasID {
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		if json.Unmarshal(msg.Params, &p) == nil {
			if k, ok := canonicalID(p.RequestID); ok {
				b.stateMu.Lock()
				cancel := b.active[k]
				b.stateMu.Unlock()
				if cancel != nil {
					cancel()
				}
			}
		}
		return
	}
	// Initialization and notifications/initialized must preserve ordering.
	if msg.Method == "initialize" || msg.Method == "notifications/initialized" {
		if (msg.Method == "initialize") != hasID {
			return
		}
		if msg.Method == "initialize" && b.currentVersion() != "" {
			b.write(rpcError(msg.ID, -32600, "Already initialized"))
			return
		}
		p, err := b.upstream(ctx, line, msg)
		if err != nil {
			if hasID {
				b.write(rpcError(msg.ID, -32000, err.Error()))
			} else {
				log.Print("gateway initialization notification failed: ", err)
			}
			return
		}
		b.write(p)
		return
	}
	if b.currentVersion() == "" {
		if hasID {
			b.write(rpcError(msg.ID, -32000, "Initialize MCP before sending requests"))
		}
		return
	}
	// The upstream has no server-initiated requests or session stream. Other
	// notifications are forwarded best-effort without manufacturing responses.
	select {
	case b.pending <- struct{}{}:
	default:
		if hasID {
			b.write(rpcError(msg.ID, -32000, "Bridge queue is full"))
		}
		return
	}
	reqCtx, cancel := context.WithCancel(ctx)
	if hasID {
		b.stateMu.Lock()
		if _, exists := b.active[id]; exists {
			b.stateMu.Unlock()
			cancel()
			<-b.pending
			b.write(rpcError(nil, -32600, "Duplicate active request ID"))
			return
		}
		b.active[id] = cancel
		b.stateMu.Unlock()
	}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			cancel()
			if hasID {
				b.stateMu.Lock()
				delete(b.active, id)
				b.stateMu.Unlock()
			}
			<-b.pending
		}()
		select {
		case b.slots <- struct{}{}:
		case <-reqCtx.Done():
			return
		}
		defer func() { <-b.slots }()
		p, err := b.upstream(reqCtx, line, msg)
		if reqCtx.Err() != nil {
			return
		} // MCP cancellation: do not send a late response.
		if err != nil {
			if hasID {
				b.write(rpcError(msg.ID, -32000, err.Error()))
			} else {
				log.Print("gateway notification failed: ", err)
			}
			return
		}
		b.write(p)
	}()
}

func (b *bridge) run(parent context.Context, in io.Reader) error {
	ctx, cancel := context.WithCancel(parent)
	b.stop = cancel
	defer cancel()
	defer b.client.CloseIdleConnections()
	// A reader goroutine lets shutdown interrupt a blocked stdin read on Windows.
	type item struct {
		line []byte
		err  error
	}
	ch := make(chan item)
	go func() {
		s := bufio.NewScanner(in)
		s.Buffer(make([]byte, 64<<10), maxMessage)
		for s.Scan() {
			p := bytes.TrimSpace(s.Bytes())
			if len(p) == 0 {
				continue
			}
			line := bytes.Clone(p)
			select {
			case ch <- item{line: line}:
			case <-ctx.Done():
				return
			}
		}
		select {
		case ch <- item{err: s.Err()}:
		case <-ctx.Done():
		}
	}()
	defer func() { cancel(); b.wg.Wait() }()
	for {
		select {
		case <-ctx.Done():
			return nil
		case x := <-ch:
			if x.line == nil {
				return x.err
			}
			b.handle(ctx, x.line)
		}
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
func main() {
	log.SetFlags(0)
	log.SetOutput(os.Stderr)
	raw := flag.String("gateway", env("GEMINI_GATEWAY_URL", "http://127.0.0.1:18989"), "Gateway base URL or /mcp URL")
	timeout := flag.Duration("timeout", 5*time.Minute, "HTTP request timeout (e.g. 5m)")
	parallel := flag.Int("parallel", 8, "Max concurrent gateway requests (1-8)")
	ver := flag.Bool("version", false, "Print version and exit")
	flag.Parse()
	if *ver {
		fmt.Println(version)
		return
	}
	if flag.NArg() != 0 || *timeout <= 0 || *parallel < 1 || *parallel > 8 {
		log.Fatal("invalid arguments: timeout must be positive and parallel must be 1-8")
	}
	ep, err := endpoint(*raw)
	if err != nil {
		log.Fatal(err)
	}
	key := strings.TrimSpace(os.Getenv("GEMINI_GATEWAY_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("GEMINI_GATEWAY_KEY"))
	}
	if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
		log.Fatal("set GEMINI_GATEWAY_API_KEY to a valid gateway client key")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	b := newBridge(config{ep, key, *timeout, *parallel}, os.Stdout)
	if err = b.run(ctx, os.Stdin); err != nil {
		log.Fatal("stdin read failed (message may exceed limit)")
	}
}
