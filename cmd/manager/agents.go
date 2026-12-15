package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type agentProfile struct {
	name, transport string
	rel             []string
	format          string
}

var agentProfiles = []agentProfile{
	{"Google Antigravity", "HTTP", []string{".gemini", "config", "mcp_config.json"}, "antigravity"},
	{"腾讯 WorkBuddy", "stdio", []string{".workbuddy", "mcp.json"}, "workbuddy"},
	{"DeepSeek Harness", "HTTP", nil, "dsh"},
	{"Claude Code", "HTTP", []string{".claude.json"}, "claude"},
	{"OpenAI Codex", "HTTP", []string{".codex", "config.toml"}, "codex"},
	{"Cursor", "HTTP", []string{".cursor", "mcp.json"}, "cursor"},
	{"OpenCode", "HTTP", []string{".config", "opencode", "opencode.json"}, "opencode"},
	{"Claude Desktop", "stdio", []string{"Claude", "claude_desktop_config.json"}, "desktop"},
}

const agentServer = "gemini"
const configLimit = 8 << 20

func agentPath(a agentProfile, home, appdata string) string {
	if len(a.rel) == 0 {
		return ""
	}
	base := home
	if a.format == "desktop" {
		base = appdata
	}
	if !filepath.IsAbs(base) {
		return ""
	}
	p := filepath.Join(append([]string{base}, a.rel...)...)
	if a.format == "antigravity" { // App docs direct users to Copy Config File Path; don't invent a missing path.
		old := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
		_, e1 := os.Lstat(p)
		_, e2 := os.Lstat(old)
		if e1 == nil && os.IsNotExist(e2) {
			return p
		}
		if e2 == nil && os.IsNotExist(e1) {
			return old
		}
		return ""
	}
	// Only use documented custom roots when explicitly configured in the environment.
	if a.format == "codex" {
		if v := os.Getenv("CODEX_HOME"); filepath.IsAbs(v) {
			p = filepath.Join(v, "config.toml")
		}
	}
	if a.format == "opencode" {
		if v := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(v) {
			p = filepath.Join(v, "opencode", "opencode.json")
		}
		if v := os.Getenv("OPENCODE_CONFIG"); v != "" {
			return ""
		}
		if _, e := os.Lstat(p + "c"); !os.IsNotExist(e) {
			return p + "c"
		}
	}
	return p
}
func agentEntry(a agentProfile, key, exe string) ([]string, map[string]any) {
	h := map[string]string{"Authorization": "Bearer " + key}
	u := origin + "/mcp"
	entry := map[string]any{"url": u, "headers": h}
	path := []string{"mcpServers", agentServer}
	switch a.format {
	case "antigravity":
		entry = map[string]any{"serverUrl": u, "headers": h, "timeoutSeconds": 330}
	case "claude":
		entry["type"] = "http"
	case "workbuddy", "desktop":
		entry = map[string]any{"command": exe, "args": []string{"-gateway", origin, "-timeout", "5m"}, "env": map[string]string{"GEMINI_GATEWAY_API_KEY": key}}
		if a.format == "workbuddy" {
			entry["type"] = "stdio"
		}
	case "opencode":
		path = []string{"mcp", "servers", agentServer}
		entry["type"] = "remote"
		entry["oauth"] = false
		entry["protocol"] = "legacy"
		entry["timeout"] = map[string]int{"execution": 330000}
	}
	return path, entry
}
func agentConfig(a agentProfile, key, exe string) string {
	if a.format == "codex" {
		return codexConfig(origin, key)
	}
	if a.format == "dsh" {
		b, _ := json.MarshalIndent(map[string]any{"serverName": agentServer, "transport": "streamable-http", "url": origin + "/mcp", "headers": map[string]string{"Authorization": "Bearer " + key}, "toolCallTimeoutMs": 330000}, "", "  ")
		return string(b)
	}
	path, entry := agentEntry(a, key, exe)
	var v any = entry
	for i := len(path) - 1; i >= 0; i-- {
		v = map[string]any{path[i]: v}
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}

// Reject duplicate keys at every depth: a rewrite must not silently discard data.
func checkJSON(d *json.Decoder) error {
	t, e := d.Token()
	if e != nil {
		return e
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			if e != nil {
				return e
			}
			s, ok := k.(string)
			if !ok || seen[s] {
				return errors.New("duplicate or invalid JSON key")
			}
			seen[s] = true
			if e = checkJSON(d); e != nil {
				return e
			}
		}
		_, e = d.Token()
		return e
	case json.Delim('['):
		for d.More() {
			if e = checkJSON(d); e != nil {
				return e
			}
		}
		_, e = d.Token()
		return e
	}
	return nil
}
func parseObject(b []byte) (map[string]json.RawMessage, error) {
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(b) {
		return nil, errors.New("配置不是有效 UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e := checkJSON(d); e != nil {
		return nil, errors.New("配置不是无重复键的标准 JSON；请使用复制配置手动合并")
	}
	if _, e := d.Token(); e != io.EOF {
		return nil, errors.New("JSON 含额外内容")
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, errors.New("配置必须是 JSON 对象")
	}
	return m, nil
}
func mergeEntry(old []byte, path []string, entry json.RawMessage) ([]byte, error) {
	m, e := parseObject(old)
	if e != nil {
		return nil, e
	}
	k := path[0]
	if len(path) == 1 {
		if v, ok := m[k]; ok {
			var a, b any
			da := json.NewDecoder(bytes.NewReader(v))
			da.UseNumber()
			db := json.NewDecoder(bytes.NewReader(entry))
			db.UseNumber()
			_ = da.Decode(&a)
			_ = db.Decode(&b)
			va, _ := json.Marshal(a)
			vb, _ := json.Marshal(b)
			if !bytes.Equal(va, vb) {
				return nil, errors.New("已存在不同的 gemini 服务；为保护原配置，请先手动改名或移除")
			}
		}
		m[k] = entry
	} else {
		child, ok := m[k]
		if !ok {
			child = []byte("{}")
		}
		v, e := mergeEntry(child, path[1:], entry)
		if e != nil {
			return nil, e
		}
		m[k] = v
	}
	b, e := json.MarshalIndent(m, "", "  ")
	return append(b, '\n'), e
}
func mergedAgent(a agentProfile, old []byte, exists bool, key, exe string) ([]byte, error) {
	if a.format == "dsh" {
		return nil, errors.New("请在 Harness 设置中新增 HTTP MCP 服务")
	}
	if a.format == "codex" {
		next := []byte(agentConfig(a, key, exe))
		if exists && len(bytes.TrimSpace(old)) > 0 && !bytes.Equal(old, next) {
			return nil, errors.New("已有 TOML 配置：请复制专用段并手动合并，避免破坏其他设置")
		}
		return next, nil
	}
	if !exists {
		old = []byte("{}")
	}
	if a.format == "opencode" && exists {
		m, e := parseObject(old)
		if e != nil {
			return nil, e
		}
		if raw, ok := m["mcp"]; ok {
			obj, e := parseObject(raw)
			if e != nil {
				return nil, e
			}
			if _, ok := obj["servers"]; !ok && len(obj) > 0 {
				return nil, errors.New("可能为 OpenCode V1 配置；请按版本手动合并，未修改文件")
			}
		}
	}
	path, entry := agentEntry(a, key, exe)
	b, _ := json.Marshal(entry)
	return mergeEntry(old, path, b)
}
func readConfig(path string) ([]byte, bool, error) {
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil, false, nil
	}
	if e != nil {
		return nil, false, e
	}
	if !st.Mode().IsRegular() || st.Size() > configLimit {
		return nil, false, errors.New("拒绝非普通文件或过大配置")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, false, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, configLimit+1))
	if len(b) > configLimit {
		return nil, false, errors.New("配置过大")
	}
	return b, true, e
}
func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

type agentBackup struct {
	Path          string
	Existed       bool
	Old           []byte
	InstalledHash string
}

func backupPath(dir, path string) string {
	return filepath.Join(dir, digest([]byte(strings.ToLower(filepath.Clean(path))))+".json")
}
func atomicWrite(path string, b []byte) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".gemini-mcp-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func installAgent(a agentProfile, path, dir, key, exe string) error {
	if !filepath.IsAbs(path) || key == "" {
		return errors.New("缺少有效配置路径或密钥")
	}
	ext := strings.ToLower(filepath.Ext(path))
	if a.format == "codex" && ext != ".toml" || a.format != "codex" && ext != ".json" && ext != ".jsonc" {
		return errors.New("配置文件扩展名不匹配")
	}
	if a.transport == "stdio" {
		if s, e := os.Stat(exe); e != nil || !s.Mode().IsRegular() {
			return errors.New("stdio Bridge EXE 不存在")
		}
	}
	old, exists, e := readConfig(path)
	if e != nil {
		return e
	}
	next, e := mergedAgent(a, old, exists, key, exe)
	if e != nil {
		return e
	}
	if bytes.Equal(old, next) && exists {
		return nil
	}
	bp := backupPath(dir, path)
	if _, e = os.Lstat(bp); !os.IsNotExist(e) {
		return errors.New("已有恢复记录；请先恢复，避免覆盖原始备份")
	}
	record, _ := json.Marshal(agentBackup{path, exists, old, digest(next)})
	if e = atomicWrite(bp, record); e != nil {
		return fmt.Errorf("备份失败：%w", e)
	}
	// Re-read after writing backup to catch ordinary concurrent changes.
	check, ex, e := readConfig(path)
	if e != nil || ex != exists || !bytes.Equal(check, old) {
		_ = os.Remove(bp)
		return errors.New("配置已被其他进程修改，未写入")
	}
	if e = atomicWrite(path, next); e != nil {
		_ = os.Remove(bp)
		return e
	}
	return nil
}
func restoreAgent(path, dir string) error {
	bp := backupPath(dir, path)
	raw, e := os.ReadFile(bp)
	if e != nil {
		return errors.New("没有可用的恢复记录")
	}
	var b agentBackup
	if json.Unmarshal(raw, &b) != nil || b.Path != path {
		return errors.New("恢复记录无效")
	}
	now, exists, e := readConfig(path)
	if e != nil || !exists || digest(now) != b.InstalledHash {
		return errors.New("配置安装后已改变，拒绝覆盖；请手动恢复备份")
	}
	if b.Existed {
		e = atomicWrite(path, b.Old)
	} else {
		e = os.Remove(path)
	}
	if e != nil {
		return e
	}
	return os.Remove(bp)
}

// File status is deliberately not a claim that a third-party client has loaded the server.
func agentFileStatus(a agentProfile, path, key, exe string) string {
	if a.format == "dsh" {
		return "在 Harness 设置中添加"
	}
	if path == "" {
		return "需选择配置文件"
	}
	raw, exists, e := readConfig(path)
	if e != nil {
		return "无法安全读取配置"
	}
	if !exists {
		return "未检测到配置文件"
	}
	if key == "" {
		return "检测到配置文件"
	}
	if a.format == "codex" {
		if bytes.Equal(raw, []byte(agentConfig(a, key, exe))) {
			return "已写入 · 待客户端验证"
		}
		return "TOML 存在 · 请手动合并"
	}
	pathKeys, expected := agentEntry(a, key, exe)
	for _, k := range pathKeys {
		m, e := parseObject(raw)
		if e != nil {
			return "格式需手动检查"
		}
		v, ok := m[k]
		if !ok {
			return "已检测 · 未发现此服务"
		}
		raw = v
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return "格式需手动检查"
	}
	b, _ := json.Marshal(v)
	want, _ := json.Marshal(expected)
	if bytes.Equal(b, want) {
		return "已配置 · 待客户端验证"
	}
	return "同名服务不同 · 请检查"
}
