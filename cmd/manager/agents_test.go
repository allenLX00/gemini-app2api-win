package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func profile(format string) agentProfile {
	for _, a := range agentProfiles {
		if a.format == format {
			return a
		}
	}
	panic(format)
}
func TestAgentConfigs(t *testing.T) {
	exe := `C:\工具\Gemini MCP Manager\gemini-mcp-bridge.exe`
	key := `demo-密钥`
	for _, a := range agentProfiles {
		t.Run(a.format, func(t *testing.T) {
			s := agentConfig(a, key, exe)
			if !strings.Contains(s, key) {
				t.Fatal("missing token")
			}
			if a.format == "codex" {
				if !strings.Contains(s, "[mcp_servers.gemini]") || !strings.Contains(s, "http_headers") {
					t.Fatal(s)
				}
				return
			}
			var m map[string]any
			if e := json.Unmarshal([]byte(s), &m); e != nil {
				t.Fatal(e)
			}
			if a.format == "dsh" {
				if m["serverName"] != "gemini" || m["transport"] != "streamable-http" || m["toolCallTimeoutMs"] != float64(330000) {
					t.Fatal(m)
				}
				return
			}
			if a.format == "opencode" {
				v := m["mcp"].(map[string]any)["servers"].(map[string]any)["gemini"].(map[string]any)
				if v["type"] != "remote" || v["oauth"] != false || v["protocol"] != "legacy" {
					t.Fatal(v)
				}
				return
			}
			v := m["mcpServers"].(map[string]any)["gemini"].(map[string]any)
			if a.transport == "stdio" {
				if v["command"] != exe || v["env"].(map[string]any)["GEMINI_GATEWAY_API_KEY"] != key {
					t.Fatal(v)
				}
			} else {
				field := "url"
				if a.format == "antigravity" {
					field = "serverUrl"
				}
				if v[field] != origin+"/mcp" || v["headers"].(map[string]any)["Authorization"] != "Bearer "+key {
					t.Fatal(v)
				}
			}
		})
	}
}
func TestAgentMergeAndRestore(t *testing.T) {
	for _, a := range agentProfiles {
		if a.format == "dsh" || a.format == "codex" {
			continue
		}
		t.Run(a.format, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, "client", "mcp.json")
			back := filepath.Join(dir, "backups")
			exe := filepath.Join(dir, "bridge.exe")
			if e := os.WriteFile(exe, []byte("mock"), 0600); e != nil {
				t.Fatal(e)
			}
			old := []byte("{\n  \"mcpServers\": {\"other\":{\"command\":\"test\"}},\"untouched\":9007199254740993\n}\n")
			if a.format == "opencode" {
				old = []byte(`{"mcp":{"servers":{"other":{"type":"remote","url":"https://example.org/mcp"}}},"untouched":9007199254740993}`)
			}
			if e := atomicWrite(p, old); e != nil {
				t.Fatal(e)
			}
			if e := installAgent(a, p, back, "test-token", exe); e != nil {
				t.Fatal(e)
			}
			b, _, e := readConfig(p)
			if e != nil || !bytes.Contains(b, []byte(`"other"`)) || !bytes.Contains(b, []byte(`9007199254740993`)) || !bytes.Contains(b, []byte(`test-token`)) {
				t.Fatal(string(b), e)
			}
			if e := installAgent(a, p, back, "test-token", exe); e != nil {
				t.Fatal("idempotent", e)
			}
			if e := installAgent(a, p, back, "new-token", exe); e == nil {
				t.Fatal("conflict overwritten")
			}
			if e := restoreAgent(p, back); e != nil {
				t.Fatal(e)
			}
			b, _, e = readConfig(p)
			if e != nil || !bytes.Equal(b, old) {
				t.Fatal("not byte exact")
			}
		})
	}
}
func TestAgentRejectUnsafeConfigs(t *testing.T) {
	a := profile("cursor")
	for _, s := range []string{`{"mcpServers":{},"mcpServers":{}}`, `{"mcpServers":{"other":{"a":1,"a":2}}}`, `{ // comment
 "mcpServers":{} }`, `{"mcpServers":null}`, `{"mcpServers":[]}`, `{"mcpServers":{"gemini":{"url":"https://other"}}}`, `{} {}`, `null`, "{\"a\":\"\xff\"}"} {
		dir := t.TempDir()
		p := filepath.Join(dir, "mcp.json")
		back := filepath.Join(dir, "backups")
		_ = os.WriteFile(p, []byte(s), 0600)
		if e := installAgent(a, p, back, "key", "unused"); e == nil {
			t.Fatalf("accepted %q", s)
		}
		b, _ := os.ReadFile(p)
		if string(b) != s {
			t.Fatal("modified rejected file")
		}
		if _, e := os.Stat(back); !os.IsNotExist(e) {
			t.Fatal("unexpected backup")
		}
	}
	if _, e := mergedAgent(profile("opencode"), []byte(`{"mcp":{"old":{"type":"remote"}}}`), true, "key", ""); e == nil {
		t.Fatal("legacy config not detected")
	}
	if _, e := mergedAgent(profile("codex"), []byte("model = \"example\"\n"), true, "key", ""); e == nil {
		t.Fatal("existing TOML accepted")
	}
	if _, e := mergedAgent(profile("dsh"), nil, false, "key", ""); e == nil {
		t.Fatal("DSH private file accepted")
	}
}
func TestAgentNewFileAndExternalEdit(t *testing.T) {
	for _, f := range []string{"cursor", "codex"} {
		t.Run(f, func(t *testing.T) {
			dir := t.TempDir()
			ext := "json"
			if f == "codex" {
				ext = "toml"
			}
			p := filepath.Join(dir, "client", "config."+ext)
			back := filepath.Join(dir, "back")
			a := profile(f)
			if e := installAgent(a, p, back, "key", ""); e != nil {
				t.Fatal(e)
			}
			orig, _ := os.ReadFile(p)
			if e := atomicWrite(p, append(append([]byte{}, orig...), '\n')); e != nil {
				t.Fatal(e)
			}
			if e := restoreAgent(p, back); e == nil {
				t.Fatal("overwrote subsequent edit")
			}
			if _, e := os.Stat(backupPath(back, p)); e != nil {
				t.Fatal("backup lost")
			}
			if e := atomicWrite(p, orig); e != nil {
				t.Fatal(e)
			}
			if e := restoreAgent(p, back); e != nil {
				t.Fatal(e)
			}
			if _, e := os.Stat(p); !os.IsNotExist(e) {
				t.Fatal("new file not removed")
			}
		})
	}
}
func TestAgentPathDetection(t *testing.T) {
	home := t.TempDir()
	app := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	if p := agentPath(profile("desktop"), home, app); p != filepath.Join(app, "Claude", "claude_desktop_config.json") {
		t.Fatal(p)
	}
	if p := agentPath(profile("antigravity"), home, app); p != "" {
		t.Fatal(p)
	}
	p := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	if e := atomicWrite(p, []byte("{}")); e != nil {
		t.Fatal(e)
	}
	if got := agentPath(profile("antigravity"), home, app); got != p {
		t.Fatal(got)
	}
	p2 := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	_ = atomicWrite(p2, []byte("{}"))
	if got := agentPath(profile("antigravity"), home, app); got != "" {
		t.Fatal(got)
	}
	t.Setenv("CODEX_HOME", app)
	if p := agentPath(profile("codex"), home, app); p != filepath.Join(app, "config.toml") {
		t.Fatal(p)
	}
	t.Setenv("OPENCODE_CONFIG", filepath.Join(home, "custom.json"))
	if p := agentPath(profile("opencode"), home, app); p != "" {
		t.Fatal(p)
	}
}

func TestAgentFileStatus(t *testing.T) {
	a := profile("cursor")
	p := filepath.Join(t.TempDir(), "mcp.json")
	if s := agentFileStatus(a, p, "key", ""); s != "未检测到配置文件" {
		t.Fatal(s)
	}
	if e := atomicWrite(p, []byte(agentConfig(a, "key", ""))); e != nil {
		t.Fatal(e)
	}
	if s := agentFileStatus(a, p, "key", ""); s != "已配置 · 待客户端验证" {
		t.Fatal(s)
	}
	if s := agentFileStatus(a, p, "other", ""); s != "同名服务不同 · 请检查" {
		t.Fatal(s)
	}
}
