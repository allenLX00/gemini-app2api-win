package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAddonArgs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Some App", "resources")
	cases := []struct {
		a    addonAction
		want []string
	}{
		{addonAction{"desktop", "check", p}, []string{"scripts/deploy.mjs", "--resources", p, "--check"}},
		{addonAction{"desktop", "apply", p}, []string{"scripts/deploy.mjs", "--resources", p}},
		{addonAction{"desktop", "restore", p}, []string{"scripts/deploy.mjs", "--resources", p, "--restore"}},
		{addonAction{"ide", "apply", p}, []string{"scripts/ide.mjs", "apply", "--resources", p}},
		{addonAction{"ide", "launch", p}, []string{"scripts/ide.mjs", "launch", "--resources", p}},
		{addonAction{"proxy", "open", ""}, []string{"scripts/desktop-service.mjs", "start", "--open"}},
	}
	for _, c := range cases {
		got, e := c.a.args()
		if e != nil || !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%+v: %v %v", c.a, got, e)
		}
	}
	for _, a := range []addonAction{{"desktop", "--patch-language-server", p}, {"ide", "apply", "relative"}, {"proxy", "exec", p}, {"other", "apply", p}} {
		if _, e := a.args(); e == nil {
			t.Fatal("accepted", a)
		}
	}
}
func TestAddonPreflight(t *testing.T) {
	for _, kind := range []string{"desktop", "ide"} {
		a := addonAction{kind, "apply", t.TempDir()}
		var actions []string
		_, e := executeAddon(a, func(a addonAction) (string, error) {
			actions = append(actions, a.action)
			return "unsupported", errors.New("not supported")
		})
		if e == nil || !reflect.DeepEqual(actions, []string{"check"}) {
			t.Fatal(actions, e)
		}
		actions = nil
		_, e = executeAddon(a, func(a addonAction) (string, error) { actions = append(actions, a.action); return "ok", nil })
		if e != nil || !reflect.DeepEqual(actions, []string{"check", "apply"}) {
			t.Fatal(actions, e)
		}
	}
}
func TestAddonImport(t *testing.T) {
	s, e := addonImport("fake-key", "gemini-hydrogen")
	if e != nil {
		t.Fatal(e)
	}
	var v struct{ Models []map[string]any }
	if e = json.Unmarshal([]byte(s), &v); e != nil || len(v.Models) != 1 {
		t.Fatal(e, s)
	}
	m := v.Models[0]
	for k, w := range map[string]string{"apiUrl": origin + "/v1", "apiKey": "fake-key", "externalModelName": "gemini-hydrogen", "provider": "custom", "apiFormat": "openai"} {
		if m[k] != w {
			t.Fatal(k, m[k])
		}
	}
	if m["maxRetries"] != float64(0) {
		t.Fatal(m)
	}
	s2, _ := addonImport("fake-key", "gemini-neon")
	if s == s2 {
		t.Fatal("models collided")
	}
	if _, e := addonImport("", "gemini-hydrogen"); e == nil {
		t.Fatal("missing key")
	}
}
func TestAddonPaths(t *testing.T) {
	p := t.TempDir()
	for _, c := range []struct{ k, f, w string }{{"desktop", filepath.Join(p, "app.asar"), p}, {"ide", filepath.Join(p, "app", "product.json"), p}} {
		if e := os.MkdirAll(filepath.Dir(c.f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(c.f, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
		w, e := addonResources(c.k, c.f)
		if e != nil || w != c.w {
			t.Fatal(w, e)
		}
		if _, e = addonResources("wrong", c.f); e == nil {
			t.Fatal("wrong kind")
		}
	}
}
func TestAddonSafety(t *testing.T) {
	out := addonEnv([]string{"Path=ok", "node_options=bad", "GEMINI_GATEWAY_KEY=secret", "NODE_TLS_REJECT_UNAUTHORIZED=0"})
	if !reflect.DeepEqual(out, []string{"Path=ok"}) {
		t.Fatal(out)
	}
	var b addonOutput
	n, e := b.Write([]byte(strings.Repeat("x", 20000)))
	if n != 20000 || e != nil || len(b.b) != 16384 {
		t.Fatal(n, e, len(b.b))
	}
	if addonReady(t.TempDir()) {
		t.Fatal("missing bundle accepted")
	}
}

func TestAddonProcessName(t *testing.T) {
	for _, n := range []string{"Antigravity.exe", "Antigravity IDE.exe", "language_server_windows_x64.exe", "agy.exe"} {
		if !addonProcessName(n) {
			t.Fatal(n)
		}
	}
	if addonProcessName("GeminiMCPManager.exe") {
		t.Fatal("manager mistaken for Antigravity")
	}
}
