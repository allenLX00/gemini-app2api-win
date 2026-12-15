package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Only an explicit HTTP(S) CONNECT proxy is supported. No credentials are
// accepted in this UI, so neither settings nor error messages contain secrets.
type networkSettings struct {
	Mode    string `json:"mode"`
	Address string `json:"address,omitempty"`
}

const localBypass = "localhost,127.0.0.1,::1,[::1]"

func defaultNetwork() networkSettings { return networkSettings{Mode: "direct"} }
func proxyURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) > 512 || strings.ContainsAny(s, "\r\n\t ") {
		return "", errors.New("代理地址无效")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, e := url.Parse(s)
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" || u.Port() == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("请输入 HTTP(S) 代理地址和端口，例如 http://127.0.0.1:7890；不支持账号密码或 SOCKS")
	}
	p, e := strconv.Atoi(u.Port())
	if e != nil || p < 1 || p > 65535 {
		return "", errors.New("代理端口必须为 1–65535")
	}
	host := u.Hostname()
	if strings.Contains(host, "%") {
		return "", errors.New("代理主机格式无效")
	}
	if ip := net.ParseIP(host); ip == nil {
		for _, c := range host {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
				return "", errors.New("代理主机格式无效")
			}
		}
	}
	if (strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") || (net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback())) && (p == 18989 || p == 18765) {
		return "", errors.New("不能将本地网关或 OAuth 回调端口设为代理")
	}
	return u.Scheme + "://" + net.JoinHostPort(host, strconv.Itoa(p)), nil
}
func (s networkSettings) normalized() (networkSettings, error) {
	switch s.Mode {
	case "direct", "system":
		s.Address = ""
	case "manual":
		v, e := proxyURL(s.Address)
		if e != nil {
			return s, e
		}
		s.Address = v
	default:
		return s, errors.New("未知网络模式")
	}
	return s, nil
}
func (s networkSettings) resolve(system func() (string, error)) (string, error) {
	s, e := s.normalized()
	if e != nil {
		return "", e
	}
	switch s.Mode {
	case "direct":
		return "", nil
	case "manual":
		return s.Address, nil
	default:
		v, e := system()
		if e != nil {
			return "", e
		}
		return proxyURL(v)
	}
}
func networkPath(data string) string {
	return filepath.Join(filepath.Dir(data), "network-settings.json")
}
func loadNetwork(data string) (networkSettings, error) {
	b, e := os.ReadFile(networkPath(data))
	if os.IsNotExist(e) {
		return defaultNetwork(), nil
	}
	if e != nil {
		return networkSettings{}, e
	}
	var s networkSettings
	if len(b) > 4096 || json.Unmarshal(b, &s) != nil {
		return s, errors.New("网络配置文件无效，请在界面重新保存")
	}
	return s.normalized()
}
func saveNetwork(data string, s networkSettings) error {
	s, e := s.normalized()
	if e != nil {
		return e
	}
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	return atomicWrite(networkPath(data), b)
}

// Windows static proxy strings may be either host:port or protocol mappings.
// Only the HTTPS mapping is relevant for Google; never substitute SOCKS.
func staticProxy(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "=") {
		return proxyURL(s)
	}
	for _, part := range strings.Split(s, ";") {
		k, v, ok := strings.Cut(part, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), "https") {
			return proxyURL(v)
		}
	}
	return "", errors.New("Windows 未设置 HTTPS 目标的手动代理，请选择手动模式")
}
func proxyEnv(parent []string, proxy string) []string {
	var out []string
	for _, v := range parent {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(k) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "NODE_USE_ENV_PROXY":
			continue
		}
		out = append(out, v)
	}
	out = append(out, "NO_PROXY="+localBypass)
	if proxy != "" {
		out = append(out, "HTTP_PROXY="+proxy, "HTTPS_PROXY="+proxy)
	}
	return out
}

// A credential-free HTTPS probe only checks the selected route, not OAuth
// validity, account eligibility or the native RPC. TLS verification stays on.
func probeNetwork(proxy, target string) (int, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	if proxy != "" {
		u, e := url.Parse(proxy)
		if e != nil {
			return 0, e
		}
		tr.Proxy = http.ProxyURL(u)
	}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := c.Get(target)
	if e != nil {
		return 0, e
	}
	defer r.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	if r.StatusCode == 407 || r.StatusCode >= 500 {
		return r.StatusCode, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return r.StatusCode, nil
}
