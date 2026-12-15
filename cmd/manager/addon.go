package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Upstream owns writes, compatibility checks and rollback. Never use a shell
// or modify entitlement checks or language-server binaries ourselves.
type addonAction struct{ kind, action, resources string }

func (a addonAction) args() ([]string, error) {
	if a.kind == "proxy" {
		switch a.action {
		case "open":
			return []string{"scripts/desktop-service.mjs", "start", "--open"}, nil
		case "stop", "status":
			return []string{"scripts/desktop-service.mjs", a.action}, nil
		}
		return nil, errors.New("未知代理操作")
	}
	if !filepath.IsAbs(a.resources) {
		return nil, errors.New("请选择明确的 resources 路径")
	}
	switch a.kind {
	case "desktop":
		args := []string{"scripts/deploy.mjs", "--resources", a.resources}
		switch a.action {
		case "check":
			args = append(args, "--check")
		case "apply":
		case "restore":
			args = append(args, "--restore")
		default:
			return nil, errors.New("未知桌面版操作")
		}
		return args, nil
	case "ide":
		switch a.action {
		case "check", "apply", "restore", "status", "launch":
			return []string{"scripts/ide.mjs", a.action, "--resources", a.resources}, nil
		}
	}
	return nil, errors.New("未知扩展操作")
}

// Conservative guard: refuse writes if an Antigravity or common language-server
// process is still running, even if it belongs to another installation.
func addonProcessName(name string) bool {
	name = strings.ToLower(name)
	return name == "antigravity.exe" || name == "antigravity ide.exe" || name == "antigravity-ide.exe" || name == "agy.exe" || name == "language_server.exe" || strings.HasPrefix(name, "language_server_windows_")
}
func addonEnv(env []string) []string {
	var out []string
	for _, v := range env {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(k) {
		case "NODE_OPTIONS", "NODE_PATH", "NODE_EXTRA_CA_CERTS", "NODE_TLS_REJECT_UNAUTHORIZED", "ANTIGRAVITY_ADDON_STATE_DIR", "GEMINI_GATEWAY_API_KEY", "GEMINI_GATEWAY_KEY":
			continue
		}
		out = append(out, v)
	}
	return out
}
func addonReady(root string) bool {
	for _, p := range []string{"runtime/node.exe", "addon/scripts/deploy.mjs", "addon/scripts/ide.mjs", "addon/scripts/desktop-service.mjs", "addon/dist/desktop.js", "addon/node_modules/@electron/asar/package.json"} {
		if s, e := os.Stat(filepath.Join(root, filepath.FromSlash(p))); e != nil || !s.Mode().IsRegular() {
			return false
		}
	}
	return true
}

type addonOutput struct{ b []byte }

func (o *addonOutput) Write(p []byte) (int, error) {
	n := len(p)
	remain := 16384 - len(o.b)
	if remain > 0 {
		if len(p) > remain {
			p = p[:remain]
		}
		o.b = append(o.b, p...)
	}
	return n, nil
}
func runAddon(root string, a addonAction) (string, error) {
	args, e := a.args()
	if e != nil {
		return "", e
	}
	if !addonReady(root) {
		return "", errors.New("扩展组件缺失，请使用 v0.6.1 完整便携包")
	}
	cmd := exec.Command(filepath.Join(root, "runtime", "node.exe"), args...)
	cmd.Dir = filepath.Join(root, "addon")
	cmd.Env = addonEnv(os.Environ())
	hideWindow(cmd)
	var out addonOutput
	cmd.Stdout = &out
	cmd.Stderr = &out
	e = cmd.Run()
	s := strings.TrimSpace(strings.ToValidUTF8(string(out.b), "�"))
	// Service commands may return management tokens; never display or log them.
	if a.kind == "proxy" {
		s = ""
	} else {
		r := []rune(s)
		if len(r) > 2500 {
			s = string(r[:2500]) + "…"
		}
	}
	if e != nil {
		return s, fmt.Errorf("上游命令失败: %w", e)
	}
	return s, nil
}

type addonRunner func(addonAction) (string, error)

func executeAddon(a addonAction, run addonRunner) (string, error) {
	if _, e := a.args(); e != nil {
		return "", e
	}
	if a.action == "apply" {
		check := a
		check.action = "check"
		s, e := run(check)
		if e != nil {
			return s, fmt.Errorf("兼容性检查未通过，未安装: %w", e)
		}
	}
	return run(a)
}
func addonResources(kind, selected string) (string, error) {
	if !filepath.IsAbs(selected) {
		return "", errors.New("需要绝对路径")
	}
	s, e := os.Stat(selected)
	if e != nil || !s.Mode().IsRegular() {
		return "", errors.New("未找到安装文件")
	}
	if kind == "desktop" && strings.EqualFold(filepath.Base(selected), "app.asar") {
		return filepath.Dir(selected), nil
	}
	if kind == "ide" && strings.EqualFold(filepath.Base(selected), "product.json") && strings.EqualFold(filepath.Base(filepath.Dir(selected)), "app") {
		return filepath.Dir(filepath.Dir(selected)), nil
	}
	return "", errors.New("选择的文件与客户端类型不符")
}
func addonImport(key, model string) (string, error) {
	if strings.TrimSpace(key) == "" || !validID(model) {
		return "", errors.New("缺少有效模型或密钥")
	}
	h := sha256.Sum256([]byte(model))
	entry := map[string]any{"name": fmt.Sprintf("models/gemini-manager-%x", h[:8]), "displayName": "Local Gemini · " + model, "provider": "custom", "apiFormat": "openai", "apiUrl": origin + "/v1", "apiKey": key, "externalModelName": model, "enabled": true, "timeout": 300000, "maxRetries": 0}
	b, e := json.MarshalIndent(map[string]any{"models": []any{entry}}, "", "  ")
	return string(b), e
}
