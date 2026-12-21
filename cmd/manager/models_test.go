package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelsAndRealRequest(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake" {
			t.Error("missing auth")
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			if r.Method != "GET" {
				t.Error("wrong method")
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"gemini-neon"},{"id":"gemini-helium"},{"id":"gemini-neon"},{"id":"bad\nitem"}]}`))
		case "/v1/chat/completions":
			calls++
			var v struct {
				Model    string
				Stream   bool
				Messages []struct{ Role, Content string }
			}
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&v) != nil || v.Model != "gemini-helium" || v.Stream || len(v.Messages) != 1 || v.Messages[0].Role != "user" {
				t.Error("bad chat request")
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"你好！\nHello!"}}]}`))
		default:
			t.Error("unexpected endpoint")
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	g := newGateway(srv.URL)
	ids, err := g.models("fake")
	if err != nil || strings.Join(ids, ",") != "gemini-helium,gemini-neon" || calls != 0 {
		t.Fatal(ids, err, calls)
	}
	got, err := g.testModel(context.Background(), "fake", "gemini-helium")
	if err != nil || got != "你好！ Hello!" || calls != 1 {
		t.Fatal(got, err, calls)
	}
}
func TestModelFailure(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{502, `{"error":{"code":"NATIVE_PRECONDITION_REQUIRED","message":"secret body"}}`, "NATIVE_PRECONDITION_REQUIRED"},
		{200, `{"choices":[]}`, "未收到有效文本响应"},
		{200, `{"choices":[{"message":{"content":" "}}]}`, "未收到有效文本响应"},
		{200, `{"error":{"message":"bad"},"choices":[{"message":{"content":"hello"}}]}`, "未收到有效文本响应"},
	} {
		t.Run(tc.want+tc.body[:10], func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer s.Close()
			_, err := newGateway(s.URL).testModel(context.Background(), "fake", "gemini-hydrogen")
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret body") {
				t.Fatal(err)
			}
		})
	}
}
func TestCancelledModelRequest(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("cancelled request sent") }))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newGateway(s.URL).testModel(ctx, "fake", "gemini-hydrogen"); err == nil {
		t.Fatal("cancelled request succeeded")
	}
}
func TestModelSelectionAndAPIConfig(t *testing.T) {
	// 上游 v1.19.0 目录（按网关返回并排序后）：默认应选 gemini-helium（FAST）。
	m := "gemini-auto\ngemini-carbon\ngemini-helium\ngemini-neon"
	if chooseModel(m, "") != "gemini-helium" || chooseModel(m, "gemini-neon") != "gemini-neon" || chooseModel("", "gemini-neon") != "" {
		t.Fatal("selection")
	}
	// 旧版上游只有 gemini-hydrogen（无 helium）时仍优先它，兼容旧网关。
	if chooseModel("gemini-carbon\ngemini-hydrogen\ngemini-neon", "") != "gemini-hydrogen" {
		t.Fatal("legacy hydrogen fallback")
	}
	// 列表里既无 helium 也无 hydrogen 时退回 gemini-auto，再退回首项。
	if chooseModel("gemini-auto\ngemini-carbon\ngemini-neon", "") != "gemini-auto" {
		t.Fatal("auto fallback")
	}
	if chooseModel("alpha\nbeta", "") != "alpha" {
		t.Fatal("first fallback")
	}
	if s := apiConfig("fake", "gemini-helium"); !strings.Contains(s, "http://127.0.0.1:18989/v1") || !strings.Contains(s, "Model: gemini-helium") {
		t.Fatal(s)
	}
	var v struct {
		Providers map[string]struct {
			Package  string
			Settings map[string]string
			Models   map[string]any
		}
	}
	if json.Unmarshal([]byte(openCodeAPIConfig("gemini-helium")), &v) != nil {
		t.Fatal("invalid JSON")
	}
	p := v.Providers["gemini-local"]
	if p.Package != "@opencode/ai/providers/openai-compatible" || p.Settings["baseURL"] != origin+"/v1" || p.Models["gemini-helium"] == nil {
		t.Fatal(p)
	}
}
