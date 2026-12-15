package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// No credentials are sent. Token endpoint POSTs intentionally contain an empty
// form; OAuth 400/401 responses can be evidence of reachability, not login.
type diagnosticTarget struct {
	name, method, url string
	local             bool
}
type diagnosticResult struct {
	name        string
	status      int
	proto, code string
	elapsed     time.Duration
}

var googleTargets = []diagnosticTarget{
	{"Google 登录站点", "GET", "https://accounts.google.com/", false},
	{"Token 交换候选地址（v4）", "POST", "https://www.googleapis.com/oauth2/v4/token", false},
	{"Token 交换候选地址（标准）", "POST", "https://oauth2.googleapis.com/token", false},
	{"本地 Gateway 健康接口", "GET", origin + "/health", true},
}

func oauthErrorCode(s string) string {
	switch s {
	case "invalid_grant", "invalid_client", "invalid_request", "unauthorized_client", "unsupported_grant_type", "invalid_scope", "access_denied", "temporarily_unavailable", "server_error", "interaction_required", "login_required":
		return s
	}
	return ""
}
func networkErrorCode(err error) string {
	var dns *net.DNSError
	var cert x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var tlsErr *tls.CertificateVerificationError
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, syscall.ETIMEDOUT):
		return "TIMEOUT"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "ECONNREFUSED"
	case errors.Is(err, syscall.ECONNRESET):
		return "ECONNRESET"
	case errors.As(err, &cert), errors.As(err, &host), errors.As(err, &invalid), errors.As(err, &tlsErr):
		return "TLS_CERTIFICATE"
	case errors.As(err, &dns):
		return "DNS"
	case errors.As(err, &ne) && ne.Timeout():
		return "TIMEOUT"
	default:
		return "NETWORK_ERROR"
	}
}
func runDiagnostic(proxy string, target diagnosticTarget) (out diagnosticResult) {
	out.name = target.name
	begin := time.Now()
	defer func() { out.elapsed = time.Since(begin) }()
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.ForceAttemptHTTP2 = true
	var connectStatus atomic.Int32
	defer tr.CloseIdleConnections()
	// CONNECT failures are captured by status, not by arbitrary proxy text.
	if !target.local && proxy != "" {
		u, e := url.Parse(proxy)
		if e != nil {
			out.code = "INVALID_PROXY"
			return
		}
		tr.Proxy = http.ProxyURL(u)
		tr.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, r *http.Response) error {
			if r.StatusCode != 200 {
				connectStatus.Store(int32(r.StatusCode))
				return errors.New("proxy CONNECT rejected")
			}
			return nil
		}
	}
	timeout := 12 * time.Second
	if target.local {
		timeout = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, target.method, target.url, nil)
	if e != nil {
		out.code = "INVALID_REQUEST"
		return
	}
	if target.method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r, e := c.Do(req)
	if e != nil {
		if status := connectStatus.Load(); status != 0 {
			out.status = int(status)
			out.code = "PROXY_CONNECT_REJECTED"
		} else {
			out.code = networkErrorCode(e)
		}
		return
	}
	defer r.Body.Close()
	out.status = r.StatusCode
	out.proto = r.Proto
	if target.method == "POST" && r.StatusCode >= 400 && r.StatusCode < 500 {
		var v struct {
			Error string `json:"error"`
		}
		b, e := io.ReadAll(io.LimitReader(r.Body, 8193))
		if e == nil && len(b) <= 8192 && json.Unmarshal(b, &v) == nil {
			out.code = oauthErrorCode(v.Error)
		}
	}
	return
}
func diagnosticLine(r diagnosticResult) string {
	s := fmt.Sprintf("%s：", r.name)
	if r.status != 0 {
		s += fmt.Sprintf("HTTP %d", r.status)
	} else {
		s += "未收到 HTTP 响应"
	}
	if r.proto != "" {
		s += " / " + r.proto
	}
	if r.code != "" {
		s += " / " + r.code
	}
	return s + fmt.Sprintf("（%.1fs）", r.elapsed.Seconds())
}
func diagnosticReport(proxy string) string {
	results := make([]diagnosticResult, len(googleTargets))
	done := make(chan int, len(results))
	for i, t := range googleTargets {
		go func(i int, t diagnosticTarget) { results[i] = runDiagnostic(proxy, t); done <- i }(i, t)
	}
	for range results {
		<-done
	}
	lines := []string{"本次测试使用界面所选代理（可能尚未保存），本地接口直连。", "不发送授权码、Token、API Key 或模型请求。"}
	for _, r := range results {
		lines = append(lines, diagnosticLine(r))
	}
	lines = append(lines, "空 Token POST 返回 400/401 属可能的预期拒绝；仅证明收到响应，不代表授权成功。HTTP/2 仅为该探测地址协商结果。", "Token 续期、Gemini 原生 RPC 与 MCP 认证未在此探测中验证；请重新登录或手动测试模型。")
	return strings.Join(lines, "\r\n")
}

// Runtime diagnostics emit only fixed endpoint IDs, known error codes and status.
// The child process never emits or persists a request body through this path.
func safeOAuthObservation(endpoint string, status int, code string) string {
	var label string
	switch endpoint {
	case "token-v4":
		label = "Token v4"
	case "token-standard":
		label = "Token 标准地址"
	default:
		return ""
	}
	if status >= 100 && status <= 599 {
		return fmt.Sprintf("%s / HTTP %d（真实请求，非凭证保存证明）", label, status)
	}
	switch code {
	case "ETIMEDOUT", "ECONNREFUSED", "ECONNRESET", "ENOTFOUND", "EAI_AGAIN", "UND_ERR_CONNECT_TIMEOUT", "UND_ERR_HEADERS_TIMEOUT", "UND_ERR_SOCKET", "CERT_HAS_EXPIRED", "UNABLE_TO_VERIFY_LEAF_SIGNATURE", "DEPTH_ZERO_SELF_SIGNED_CERT", "ERR_TLS_CERT_ALTNAME_INVALID", "NETWORK_ERROR":
		return label + " / " + code
	}
	return ""
}
